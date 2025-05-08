// main.go - Punto de entrada del sistema de recompensas Stellar
package main

import (
	"encoding/json"
	"fmt" // Still needed for cleanup logging
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/munay/xshib-rewards-system/appcontext" // Using the new appcontext package
	"github.com/munay/xshib-rewards-system/cmd"        // Import the new cmd package
	"github.com/munay/xshib-rewards-system/config"
	"github.com/munay/xshib-rewards-system/env"
	"github.com/munay/xshib-rewards-system/models"
	"github.com/munay/xshib-rewards-system/rewards"
	"github.com/munay/xshib-rewards-system/scheduler"
	"github.com/munay/xshib-rewards-system/stellar"
	// "github.com/munay/xshib-rewards-system/ui" // No longer directly used here
	"sync"                         // Added for Mutex
	"github.com/fsnotify/fsnotify" // Added for file watching
	"github.com/sirupsen/logrus"
)

// Global instances
var (
	globalAppCtx    *appcontext.AppContext
	configWatcher   *fsnotify.Watcher // Added watcher instance
	reloadScheduled bool              // Flag to debounce reloads
	reloadMutex     sync.Mutex        // Mutex to protect reloadScheduled flag
	reloadDebounce  = 2 * time.Second // Debounce duration
)

func main() {
	// Configurar logging
	logFile := setupLogging()            // setupLogging now returns the logFile
	defer cleanup(logFile, globalAppCtx) // Pass resources to cleanup

	// Configurar manejo de señales
	setupSignalHandler(logFile, globalAppCtx) // Pass resources to signal handler's cleanup

	logrus.Info("Iniciando sistema de recompensas Stellar...")

	err := godotenv.Load()
	if err != nil {
		logrus.Warn("No se pudo cargar el archivo .env, se usarán variables de entorno del sistema")
	}
	env.LoadEnv()

	cfg, err := config.LoadConfigRaw("config.json")
	if err != nil {
		logrus.WithError(err).Fatal("Error al cargar la configuración inicial usando LoadConfigRaw")
	}
	logInitialConfigDebug(cfg) // Log initial config details

	stellar.InitHorizonClient(cfg.HorizonURL, cfg.Network)
	horizonClientGetter := stellar.GetHorizonClient
	payoutsCacheInstance := models.NewPayoutsCache()
	calculatorInstance := rewards.NewCalculator(cfg, horizonClientGetter, payoutsCacheInstance)
	payoutExecutorInstance := rewards.NewPayoutExecutor(cfg, horizonClientGetter, payoutsCacheInstance)
	schedulerInstance := scheduler.NewScheduler()

	// Initialize globalAppCtx
	globalAppCtx = &appcontext.AppContext{
		// Reader:         bufio.NewReader(os.Stdin), // Reader is no longer needed globally, handled by specific commands if necessary
		Config:         cfg, // Initial config
		Calculator:     calculatorInstance,
		PayoutExecutor: payoutExecutorInstance,
		Scheduler:      schedulerInstance,
		PayoutsCache:   payoutsCacheInstance,
		LogFile:        logFile,
		// ExecutionLock is initialized implicitly as a zero-value sync.Mutex
	}

	// --- Ejecutar ciclo inicial de cálculo y pago ---
	logrus.Info("Iniciando ciclo inicial de cálculo y pago inmediato...")
	initialRunPrograms(globalAppCtx) // Run once immediately
	logrus.Info("Ciclo inicial de cálculo y pago inmediato completado.")
	// --- Fin ciclo inicial ---

	globalAppCtx.Scheduler.Start()
	logrus.Info("Planificador de tareas iniciado")

	scheduleTasks(globalAppCtx) // Schedule tasks for subsequent runs

	go watchConfig(globalAppCtx) // Start watching config file in the background

	// Execute the Cobra CLI application
	cmd.Execute(globalAppCtx)
}

// logInitialConfigDebug remains to log config on startup
func logInitialConfigDebug(cfg *config.Config) {
	logrus.Info("--- INICIO DEBUG CONFIGURACIÓN CARGADA (RAW) ---")
	logrus.Infof("Configuración cargada exitosamente usando LoadConfigRaw. Network: %s, HorizonURL: %s", cfg.Network, cfg.HorizonURL)
	logrus.Infof("Número total de programas definidos en config: %d", len(cfg.RewardPrograms))
	activeCount := 0
	for i, p := range cfg.RewardPrograms {
		// Use local helpers for this specific logging function
		isLPEnabled := isLiquidityProgramEnabled(p.LiquidityProgram)
		isHPEnabled := isHoldingProgramEnabled(p.HoldingProgram)
		isProgramTrulyActive := p.IsActive && (isLPEnabled || isHPEnabled)
		logrus.Infof("Programa %d ID: %s, Nombre: %s", i+1, p.ProgramID, p.ProjectName)
		logrus.Infof("  IsActive (config): %v", p.IsActive)
		logrus.Infof("  Liquidity Program Enabled (logic): %v (Enabled: %v, PoolID: '%s', PoolAssets > 0: %v)",
			isLPEnabled, p.LiquidityProgram.Enabled, p.LiquidityProgram.PoolID, len(p.LiquidityProgram.PoolAssets) > 0)
		logrus.Infof("  Holding Program Enabled (logic): %v (Enabled: %v, MinBalance > 0: %v, DurationDays > 0: %v)",
			isHPEnabled, p.HoldingProgram.Enabled, p.HoldingProgram.MinBalance > 0, p.HoldingProgram.DurationDays > 0)
		logrus.Infof("  Programa considerado 'Activo' por la lógica: %v", isProgramTrulyActive)
		if isProgramTrulyActive {
			activeCount++
		}
	}
	logrus.Infof("Número total de programas considerados 'Activos' por la lógica: %d", activeCount)
	logrus.Info("--- FIN DEBUG CONFIGURACIÓN CARGADA (RAW) ---")
}

// --- Helper & Setup Functions ---

// setupLogging remains unchanged
func setupLogging() *os.File {
	logrus.SetFormatter(&logrus.TextFormatter{ForceColors: true, FullTimestamp: true})
	logrus.SetLevel(logrus.DebugLevel)
	logDir := "./logs"
	if _, err := os.Stat(logDir); os.IsNotExist(err) {
		if err := os.Mkdir(logDir, 0755); err != nil {
			logrus.WithError(err).Fatal("Error al crear directorio de logs")
		}
	}
	timestamp := time.Now().Format("2006-01-02_15-04-05")
	logFile, err := os.OpenFile(fmt.Sprintf("%s/rewards_%s.log", logDir, timestamp), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		logrus.WithError(err).Fatal("Error al abrir archivo de log")
	}
	mw := io.MultiWriter(os.Stdout, logFile)
	logrus.SetOutput(mw)
	return logFile
}

// cleanup stops scheduler and closes log file and watcher
func cleanup(logFileToClose *os.File, appCtx *appcontext.AppContext) {
	logrus.Info("Iniciando proceso de limpieza...")
	if configWatcher != nil {
		logrus.Debug("Cerrando el watcher de configuración...")
		configWatcher.Close()
		logrus.Info("Watcher de configuración cerrado.")
	}
	if appCtx != nil && appCtx.Scheduler != nil {
		logrus.Debug("Deteniendo el planificador de tareas...")
		appCtx.Scheduler.Stop()
		logrus.Info("Planificador de tareas detenido.")
	}
	if logFileToClose != nil {
		logrus.Debug("Cerrando el archivo de log...")
		logFileToClose.Close()
		fmt.Println("INFO: Archivo de log cerrado.") // Use fmt as logrus might be closed
	}
	logrus.Info("Limpieza completada.")
}

// setupSignalHandler remains unchanged
func setupSignalHandler(logFileToClose *os.File, appCtx *appcontext.AppContext) {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigChan
		logrus.Infof("Señal %v recibida, iniciando apagado graceful...", sig)
		cleanup(logFileToClose, appCtx)
		os.Exit(0)
	}()
}

// isLiquidityProgramEnabled kept here as it's used by logInitialConfigDebug
func isLiquidityProgramEnabled(lp models.LiquidityProgramConfig) bool {
	return lp.Enabled && (lp.PoolID != "" || len(lp.PoolAssets) > 0)
}

// isHoldingProgramEnabled kept here as it's used by logInitialConfigDebug
func isHoldingProgramEnabled(hp models.HoldingProgramConfig) bool {
	return hp.Enabled && (hp.MinBalance > 0 || hp.DurationDays > 0)
}

// reloadConfigAndReschedule handles reloading config and rescheduling tasks when triggered.
func reloadConfigAndReschedule(appCtx *appcontext.AppContext) {
	// This function is now triggered by the file watcher or potentially manually
	logrus.Info("Iniciando recarga de configuración y re-planificación de tareas...")
	newCfg, err := config.LoadConfigRaw("config.json")
	if err != nil {
		logrus.WithError(err).Error("WATCHER: Error al leer config.json durante la recarga.")
		return
	}

	// Use mutex to safely access globalAppCtx which might be read by scheduled tasks
	// (Although stopping the scheduler first mitigates this risk)
	// A more robust solution might involve passing context differently or using channels.
	currentJSON, errMarshalCurrent := json.Marshal(appCtx.Config)
	newJSON, errMarshalNew := json.Marshal(newCfg)
	if errMarshalCurrent != nil || errMarshalNew != nil {
		logrus.Error("WATCHER: Error al serializar configuración para comparación.")
		return
	}

	if string(currentJSON) != string(newJSON) {
		logrus.Warn("WATCHER: Cambio detectado en config.json. Recargando y re-planificando...")
		appCtx.Config = newCfg // Update the config in globalAppCtx
		appCtx.Calculator.UpdateConfig(appCtx.Config)
		appCtx.PayoutExecutor.UpdateConfig(appCtx.Config)
		logrus.Info("WATCHER: Servicios actualizados con la nueva configuración.")

		if appCtx.Scheduler != nil {
			appCtx.Scheduler.Stop() // Stop old tasks
			logrus.Info("WATCHER: Tareas antiguas detenidas.")
		} else {
			logrus.Warn("WATCHER: El planificador no estaba inicializado al intentar detener tareas.")
			return // Cannot proceed without a scheduler
		}

		// Re-initialize the scheduler instance if needed, or just restart its ticker
		// Assuming Scheduler.Start() handles restarting internal mechanisms correctly after Stop()
		appCtx.Scheduler.Start()
		logrus.Info("WATCHER: Planificador (re)iniciado.")

		scheduleTasks(appCtx) // Re-schedule ALL tasks with the new config
		logrus.Info("WATCHER: Todas las tareas re-planificadas según la nueva configuración.")
	} else {
		logrus.Info("WATCHER: config.json modificado pero sin cambios detectados en el contenido relevante.")
	}
}

// watchConfig sets up and runs the file system watcher for config.json
func watchConfig(appCtx *appcontext.AppContext) {
	var err error
	configWatcher, err = fsnotify.NewWatcher()
	if err != nil {
		logrus.WithError(err).Error("Error al crear el watcher de configuración. La recarga automática estará desactivada.")
		return
	}
	// No defer watcher.Close() here, it's closed in cleanup()

	// Goroutine to handle watcher events
	go func() {
		for {
			select {
			case event, ok := <-configWatcher.Events:
				if !ok {
					logrus.Warn("Canal de eventos del watcher de configuración cerrado.")
					return // Channel closed
				}
				// logrus.WithField("event", event.String()).Debug("Evento del watcher recibido")
				// Check if it's a write event for our config file
				// Some editors might trigger multiple events (e.g., RENAME, CHMOD, WRITE)
				// We are primarily interested in WRITE, but also handle CREATE just in case.
				// Using Op.Has avoids bitwise checks: event.Op&fsnotify.Write == fsnotify.Write
				if (event.Op.Has(fsnotify.Write) || event.Op.Has(fsnotify.Create)) && event.Name == "config.json" {
					logrus.Infof("WATCHER: Detectado evento de escritura/creación para config.json: %s", event.Op.String())

					// Debounce mechanism
					reloadMutex.Lock()
					if !reloadScheduled {
						reloadScheduled = true
						reloadMutex.Unlock() // Unlock before scheduling the timer

						// Schedule the reload after a short delay
						time.AfterFunc(reloadDebounce, func() {
							reloadConfigAndReschedule(appCtx)
							// Reset the flag after reload attempt
							reloadMutex.Lock()
							reloadScheduled = false
							reloadMutex.Unlock()
						})
						logrus.Debugf("WATCHER: Recarga de configuración programada en %v", reloadDebounce)
					} else {
						reloadMutex.Unlock() // Unlock if already scheduled
						logrus.Debug("WATCHER: Evento de escritura ignorado, recarga ya programada (debounce).")
					}
				}
			case err, ok := <-configWatcher.Errors:
				if !ok {
					logrus.Warn("Canal de errores del watcher de configuración cerrado.")
					return // Channel closed
				}
				logrus.WithError(err).Error("Error recibido del watcher de configuración.")
			}
		}
	}()

	// Add config.json to the watcher
	err = configWatcher.Add("config.json")
	if err != nil {
		logrus.WithError(err).Error("Error al añadir config.json al watcher. La recarga automática estará desactivada.")
		// Attempt to close the watcher we created if adding fails
		configWatcher.Close()
		configWatcher = nil // Ensure cleanup doesn't try to close it again
	} else {
		logrus.Info("Watcher iniciado para config.json. Los cambios se detectarán automáticamente.")
	}
}

// scheduleTasks schedules calculation and payout tasks based on config.
// It no longer schedules the config polling task.
func scheduleTasks(appCtx *appcontext.AppContext) {
	// Remove the config polling task
	// appCtx.Scheduler.AddTask("config_poll", "@every 15s", pollConfigAndRescheduleIfNeeded)
	// logrus.Info("Task config_poll scheduled with frequency @every 15s.") // Removed

	logrus.Info("Planificando tareas de cálculo y pago...")
	scheduledCount := 0
	for _, program := range appCtx.Config.RewardPrograms {
		// Check if program is truly active based on its type-specific config
		isLPEnabled := isLiquidityProgramEnabled(program.LiquidityProgram)
		isHPEnabled := isHoldingProgramEnabled(program.HoldingProgram)
		isProgramTrulyActive := program.IsActive && (isLPEnabled || isHPEnabled)

		if isProgramTrulyActive {
			// Schedule Calculation Task
			// Capture loop variable correctly for the closure
			programForCalc := program
			calcTaskID := programForCalc.ProgramID + "_calc"
			appCtx.Scheduler.AddTask(
				calcTaskID,
				programForCalc.CalculationFrequency,
				func() {
					appCtx.ExecutionLock.Lock()
					defer appCtx.ExecutionLock.Unlock()
					logrus.Infof("LOCK ACQUIRED for calculation task: %s", programForCalc.ProgramID)

					// Fetch the latest config *within* the task execution
					// to ensure it uses the most up-to-date settings if a reload happened.
					currentConfig := appCtx.Config // Access safely within task
					var latestProgramDetails models.RewardProgram
					found := false
					for _, p := range currentConfig.RewardPrograms { // Iterate over the config accessible at task runtime
						if p.ProgramID == programForCalc.ProgramID {
							latestProgramDetails = p // Assign to the existing variable declared outside the loop
							found = true
							break
						}
					}
					if !found {
						logrus.Errorf("Program %s no encontrado en la configuración actual para la tarea de cálculo programada. Saltando.", programForCalc.ProgramID)
						return // Lock will be released by defer
					}
					// Check again if the program is still considered active *by logic* in the latest config
					lpEnabled := isLiquidityProgramEnabled(latestProgramDetails.LiquidityProgram)
					hpEnabled := isHoldingProgramEnabled(latestProgramDetails.HoldingProgram)
					if !latestProgramDetails.IsActive || (!lpEnabled && !hpEnabled) {
						logrus.Infof("Programa %s ya no está activo en la configuración actual. Saltando tarea de cálculo programada.", latestProgramDetails.ProgramID)
						return // Lock will be released by defer
					}

					logrus.Infof("Ejecutando cálculo de recompensas programado para: %s (%s) usando cuenta de distribución: %s...", latestProgramDetails.ProjectName, latestProgramDetails.ProgramID, latestProgramDetails.DistributionAccountPublicKey[:12])
					err := appCtx.Calculator.CalculateRewards(latestProgramDetails) // Pass the latest details
					if err != nil {
						logrus.WithFields(logrus.Fields{"program_id": latestProgramDetails.ProgramID, "project": latestProgramDetails.ProjectName, "error": err}).Error("Error durante el cálculo de recompensas programado")
					} else {
						logrus.Infof("Cálculo de recompensas programado completado exitosamente para: %s (%s)", latestProgramDetails.ProjectName, latestProgramDetails.ProgramID)
					}
					logrus.Infof("LOCK RELEASED for calculation task: %s", programForCalc.ProgramID)
				},
			)
			logrus.Infof("Tarea '%s' planificada con frecuencia '%s'.", calcTaskID, programForCalc.CalculationFrequency)
			scheduledCount++

			// Schedule Payout Task
			// Capture loop variable correctly for the closure
			programForPayout := program
			payoutTaskID := programForPayout.ProgramID + "_payout"
			appCtx.Scheduler.AddTask(
				payoutTaskID,
				programForPayout.PayoutFrequency,
				func() {
					appCtx.ExecutionLock.Lock()
					defer appCtx.ExecutionLock.Unlock()
					logrus.Infof("LOCK ACQUIRED for payout task: %s", programForPayout.ProgramID)

					// Fetch the latest config *within* the task execution
					currentConfig := appCtx.Config // Access safely within task
					var latestProgramDetails models.RewardProgram
					found := false
					for _, p := range currentConfig.RewardPrograms { // Iterate over the config accessible at task runtime
						if p.ProgramID == programForPayout.ProgramID {
							latestProgramDetails = p // Assign to the existing variable declared outside the loop
							found = true
							break
						}
					}
					if !found {
						logrus.Errorf("Programa %s no encontrado en la configuración actual para la tarea de pago programada. Saltando.", programForPayout.ProgramID)
						return // Lock will be released by defer
					}
					// Check again if the program is still considered active *by logic* in the latest config
					lpEnabled := isLiquidityProgramEnabled(latestProgramDetails.LiquidityProgram)
					hpEnabled := isHoldingProgramEnabled(latestProgramDetails.HoldingProgram)
					if !latestProgramDetails.IsActive || (!lpEnabled && !hpEnabled) {
						logrus.Infof("Programa %s ya no está activo en la configuración actual. Saltando tarea de pago programada.", latestProgramDetails.ProgramID)
						return // Lock will be released by defer
					}

					// Check for secret key before attempting payout logic
					if latestProgramDetails.DistributionAccountSecretKey == "" {
						logrus.Errorf("Clave secreta para el programa %s (%s) no encontrada en la configuración cargada. Saltando tarea de pago programada.", latestProgramDetails.ProjectName, latestProgramDetails.ProgramID)
						return // Lock will be released by defer
					}


					logrus.Infof("Ejecutando pagos de recompensas programados para: %s (%s) desde cuenta de distribución: %s...", latestProgramDetails.ProjectName, latestProgramDetails.ProgramID, latestProgramDetails.DistributionAccountPublicKey[:12])

					appCtx.PayoutExecutor.ClearLastTransactionHashes() // Clear before this scheduled run

					pendingRewardsScheduled := appCtx.PayoutsCache.GetRewards(latestProgramDetails.ProgramID)
					unpaidRewardsScheduledExist := false
					for _, r := range pendingRewardsScheduled {
						if !r.Paid {
							unpaidRewardsScheduledExist = true
							break
						}
					}

					if !unpaidRewardsScheduledExist {
						logrus.Infof("No hay recompensas pendientes de pago para el programa %s en esta ejecución programada.", latestProgramDetails.ProjectName)
						return // Lock will be released by defer
					}

					err := appCtx.PayoutExecutor.ExecutePayouts(latestProgramDetails) // Pass the latest details
					if err != nil {
						logrus.WithFields(logrus.Fields{"program_id": latestProgramDetails.ProgramID, "project": latestProgramDetails.ProjectName, "error": err}).Error("Error general durante la ejecución de pagos programados")
					} else {
						logrus.Infof("Proceso de ejecución de pagos programados completado para: %s (%s)", latestProgramDetails.ProjectName, latestProgramDetails.ProgramID)
						txHashes := appCtx.PayoutExecutor.GetLastTransactionHashes()
						if len(txHashes) > 0 {
							logrus.Infof("Transacciones de pago exitosas enviadas para %s:", latestProgramDetails.ProjectName)
							for i, txHash := range txHashes {
								// Use network from the global AppContext config, not the program details struct
								link := stellar.GetStellarExplorerLink(txHash, appCtx.Config.Network)
								logrus.Infof("  Tx %d: %s (Link: %s)", i+1, txHash, link)
							}
						} else if unpaidRewardsScheduledExist { // Only warn if there were unpaid rewards to begin with
							logrus.Warnf("No se completó exitosamente ninguna transacción de pago para %s en esta ejecución programada, aunque había recompensas pendientes. Revisar logs para detalles.", latestProgramDetails.ProjectName)
						}
					}
					logrus.Infof("LOCK RELEASED for payout task: %s", programForPayout.ProgramID)
				},
			)
			logrus.Infof("Tarea '%s' planificada con frecuencia '%s'.", payoutTaskID, programForPayout.PayoutFrequency)
			scheduledCount++
		} else {
			logrus.Debugf("Programa '%s' (%s) no está activo o no tiene subprogramas (LP/Holding) habilitados. No se planifican tareas.", program.ProjectName, program.ProgramID)
		}
	}
	logrus.Infof("Planificación de tareas completada. %d conjuntos de tareas (calc/payout) planificados para programas activos.", scheduledCount)
}

// initialRunPrograms ejecuta un ciclo de cálculo y pago para todos los programas activos inmediatamente.
func initialRunPrograms(appCtx *appcontext.AppContext) {
	logrus.Debug("Entrando a initialRunPrograms...")
	programCount := 0
	for _, program := range appCtx.Config.RewardPrograms {
		// Check if program is truly active based on its type-specific config
		isLPEnabled := isLiquidityProgramEnabled(program.LiquidityProgram)
		isHPEnabled := isHoldingProgramEnabled(program.HoldingProgram)
		isProgramTrulyActive := program.IsActive && (isLPEnabled || isHPEnabled)

		if isProgramTrulyActive {
			programCount++
			logrus.Infof("[INITIAL RUN] Procesando programa activo: %s (%s)", program.ProjectName, program.ProgramID)

			// --- Initial Calculation ---
			func(prog models.RewardProgram) { // Use closure to capture program
				appCtx.ExecutionLock.Lock()
				defer appCtx.ExecutionLock.Unlock()
				logrus.Infof("[INITIAL RUN] LOCK ACQUIRED for calculation: %s", prog.ProgramID)
				logrus.Infof("[INITIAL RUN] Ejecutando cálculo de recompensas para: %s (%s)", prog.ProjectName, prog.ProgramID)
				err := appCtx.Calculator.CalculateRewards(prog)
				if err != nil {
					logrus.WithFields(logrus.Fields{"program_id": prog.ProgramID, "project": prog.ProjectName, "error": err}).Error("[INITIAL RUN] Error durante el cálculo de recompensas")
				} else {
					logrus.Infof("[INITIAL RUN] Cálculo de recompensas completado para: %s (%s)", prog.ProjectName, prog.ProgramID)
				}
				logrus.Infof("[INITIAL RUN] LOCK RELEASED for calculation: %s", prog.ProgramID)
			}(program) // Pass the current program to the closure

			// --- Initial Payout ---
			func(prog models.RewardProgram) { // Use closure to capture program
				appCtx.ExecutionLock.Lock()
				defer appCtx.ExecutionLock.Unlock()
				logrus.Infof("[INITIAL RUN] LOCK ACQUIRED for payout: %s", prog.ProgramID)

				// Check for secret key before attempting payout logic
				if prog.DistributionAccountSecretKey == "" {
					logrus.Errorf("[INITIAL RUN] Clave secreta para el programa %s (%s) no encontrada. Saltando pago inicial.", prog.ProjectName, prog.ProgramID)
					return // Lock will be released by defer
				}

				logrus.Infof("[INITIAL RUN] Ejecutando pagos de recompensas para: %s (%s)", prog.ProjectName, prog.ProgramID)
				appCtx.PayoutExecutor.ClearLastTransactionHashes() // Clear before this run

				pendingRewards := appCtx.PayoutsCache.GetRewards(prog.ProgramID)
				unpaidRewardsExist := false
				for _, r := range pendingRewards {
					if !r.Paid {
						unpaidRewardsExist = true
						break
					}
				}

				if !unpaidRewardsExist {
					logrus.Infof("[INITIAL RUN] No hay recompensas pendientes de pago para el programa %s.", prog.ProjectName)
					return // Lock will be released by defer
				}

				err := appCtx.PayoutExecutor.ExecutePayouts(prog)
				if err != nil {
					logrus.WithFields(logrus.Fields{"program_id": prog.ProgramID, "project": prog.ProjectName, "error": err}).Error("[INITIAL RUN] Error general durante la ejecución de pagos")
				} else {
					logrus.Infof("[INITIAL RUN] Proceso de ejecución de pagos completado para: %s (%s)", prog.ProjectName, prog.ProgramID)
					txHashes := appCtx.PayoutExecutor.GetLastTransactionHashes()
					if len(txHashes) > 0 {
						logrus.Infof("[INITIAL RUN] Transacciones de pago exitosas enviadas para %s:", prog.ProjectName)
						for i, txHash := range txHashes {
							link := stellar.GetStellarExplorerLink(txHash, appCtx.Config.Network)
							logrus.Infof("  [INITIAL RUN] Tx %d: %s (Link: %s)", i+1, txHash, link)
							// Also print to stdout for immediate feedback during initial run
							fmt.Printf("  %s↳ [INITIAL RUN] Éxito!%s Transacción: %s%s%s\n", "\u001B[32m", "\u001B[0m", "\u001B[36m", link, "\u001B[0m")
						}
					} else if unpaidRewardsExist {
						logrus.Warnf("[INITIAL RUN] No se completó exitosamente ninguna transacción de pago para %s, aunque había recompensas pendientes.", prog.ProjectName)
					}
				}
				logrus.Infof("[INITIAL RUN] LOCK RELEASED for payout: %s", prog.ProgramID)
			}(program) // Pass the current program to the closure

		} else {
			logrus.Debugf("[INITIAL RUN] Programa '%s' (%s) no está activo. Saltando ciclo inicial.", program.ProjectName, program.ProgramID)
		}
	}
	if programCount == 0 {
		logrus.Info("[INITIAL RUN] No se encontraron programas activos para ejecutar el ciclo inicial.")
	}
	logrus.Debug("Saliendo de initialRunPrograms...")
}


// Removed old runCLI, handle..., waitForEnter, selectTrulyActiveProgram, countActivePrograms, getStellarExplorerLink, getStellarExpertLiquidityPoolLink functions.
// Color constants are also removed.

// Removed old runCLI, handle..., waitForEnter, selectTrulyActiveProgram, countActivePrograms, getStellarExplorerLink, getStellarExpertLiquidityPoolLink functions.
// Color constants are also removed.
