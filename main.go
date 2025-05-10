// main.go - Punto de entrada del sistema de recompensas Stellar
package main

import (
	"encoding/json"
	"fmt" // Still needed for cleanup logging
	"io"
	"os"
	"os/signal"

	// "strings" // No longer needed after removing old printPayoutSummary
	"syscall"
	"time"

	"sync" // Added for Mutex

	"github.com/joho/godotenv"
	"github.com/munay/xshib-rewards-system/appcontext" // Using the new appcontext package
	"github.com/munay/xshib-rewards-system/cmd"        // Import the new cmd package
	"github.com/munay/xshib-rewards-system/config"
	"github.com/munay/xshib-rewards-system/env"
	"github.com/munay/xshib-rewards-system/models"
	"github.com/munay/xshib-rewards-system/rewards"
	"github.com/munay/xshib-rewards-system/scheduler"
	"github.com/munay/xshib-rewards-system/stellar"
	"github.com/munay/xshib-rewards-system/ui" // Import for PrintFinalReport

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

// ANSI color codes
const (
	ColorReset  = "\033[0m"
	ColorRed    = "\033[31m"
	ColorGreen  = "\033[32m"
	ColorYellow = "\033[33m"
	ColorBlue   = "\033[34m"
	ColorCyan   = "\033[36m"
	ColorBold   = "\033[1m"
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
	payoutExecutorInstance := rewards.NewPayoutExecutor(horizonClientGetter, payoutsCacheInstance)
	schedulerInstance := scheduler.NewScheduler()

	// Initialize globalAppCtx
	globalAppCtx = &appcontext.AppContext{
		Config:         cfg,
		Calculator:     calculatorInstance,
		PayoutExecutor: payoutExecutorInstance,
		Scheduler:      schedulerInstance,
		PayoutsCache:   payoutsCacheInstance,
		LogFile:        logFile,
	}

	logrus.Info("Iniciando ciclo inicial de cálculo y pago inmediato...")
	initialRunPrograms(globalAppCtx)
	logrus.Info("Ciclo inicial de cálculo y pago inmediato completado.")

	globalAppCtx.Scheduler.Start()
	logrus.Info("Planificador de tareas iniciado")

	scheduleTasks(globalAppCtx) // Schedule tasks for subsequent runs

	go watchConfig(globalAppCtx) // Start watching config file in the background

	cmd.Execute(globalAppCtx)
}

func logInitialConfigDebug(cfg *config.Config) {
	logrus.Info("--- INICIO DEBUG CONFIGURACIÓN CARGADA (RAW) ---")
	logrus.Infof("Configuración cargada exitosamente usando LoadConfigRaw. Network: %s, HorizonURL: %s", cfg.Network, cfg.HorizonURL)
	logrus.Infof("Número total de programas definidos en config: %d", len(cfg.RewardPrograms))
	activeCount := 0
	for i, p := range cfg.RewardPrograms {
		isLPEnabled := isLiquidityProgramEnabled(p.LiquidityProgram)
		isHPEnabled := isHoldingProgramEnabled(p.HoldingProgram)
		isProgramTrulyActive := p.IsActive && (isLPEnabled || isHPEnabled)
		logrus.Infof("Programa %d ID: %s, Nombre: %s", i+1, p.ProgramID, p.ProjectName)
		logrus.Infof("  IsActive (config): %v", p.IsActive)
		logrus.Infof("  Liquidity Program Enabled (logic): %v (Enabled: %v, PoolID: '%s', PoolAssets > 0: %v)",
			isLPEnabled, p.LiquidityProgram.Enabled, p.LiquidityProgram.PoolID, len(p.LiquidityProgram.PoolAssets) > 0)
		logrus.Infof("  Holding Program Enabled (logic): %v (Enabled: %v, DurationDays > 0: %v)", // Removed MinBalance check
			isHPEnabled, p.HoldingProgram.Enabled, p.HoldingProgram.DurationDays > 0)
		logrus.Infof("  Programa considerado 'Activo' por la lógica: %v", isProgramTrulyActive)
		if isProgramTrulyActive {
			activeCount++
		}
	}
	logrus.Infof("Número total de programas considerados 'Activos' por la lógica: %d", activeCount)
	logrus.Info("--- FIN DEBUG CONFIGURACIÓN CARGADA (RAW) ---")
}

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
		fmt.Println("INFO: Archivo de log cerrado.")
	}
	// Cancelar temporizador de reactivación si existe
	if appCtx != nil {
		appCtx.StandbyMutex.Lock()
		if appCtx.StandbyWakeupTimer != nil {
			logrus.Debug("Cancelando temporizador de reactivación pendiente...")
			appCtx.StandbyWakeupTimer.Stop()
			appCtx.StandbyWakeupTimer = nil
			logrus.Info("Temporizador de reactivación cancelado.")
		}
		appCtx.StandbyMutex.Unlock()
	}
	logrus.Info("Limpieza completada.")
}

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

func isLiquidityProgramEnabled(lp models.LiquidityProgramConfig) bool {
	return lp.Enabled && (lp.PoolID != "" || len(lp.PoolAssets) > 0)
}

func isHoldingProgramEnabled(hp models.HoldingProgramConfig) bool {
	return hp.Enabled // A holding program is enabled if its "enabled" flag is true. DurationDays can be 0.
}

func reloadConfigAndReschedule(appCtx *appcontext.AppContext) {
	logrus.Info("Iniciando recarga de configuración y re-planificación de tareas...")
	newCfg, err := config.LoadConfigRaw("config.json")
	if err != nil {
		logrus.WithError(err).Error("WATCHER: Error al leer config.json durante la recarga.")
		return
	}

	currentJSON, errMarshalCurrent := json.Marshal(appCtx.Config)
	newJSON, errMarshalNew := json.Marshal(newCfg)
	if errMarshalCurrent != nil || errMarshalNew != nil {
		logrus.Error("WATCHER: Error al serializar configuración para comparación.")
		return
	}

	if string(currentJSON) != string(newJSON) {
		logrus.Warn("WATCHER: Cambio detectado en config.json. Recargando y re-planificando...")
		appCtx.Config = newCfg
		appCtx.Calculator.UpdateConfig(appCtx.Config)
		// appCtx.PayoutExecutor.UpdateConfig(appCtx.Config) // Removed this line
		logrus.Info("WATCHER: Servicios actualizados con la nueva configuración.")

		if appCtx.Scheduler != nil {
			// Cancelar temporizador de reactivación antes de detener el scheduler
			appCtx.StandbyMutex.Lock()
			if appCtx.StandbyWakeupTimer != nil {
				logrus.Debug("WATCHER: Cancelando temporizador de reactivación pendiente antes de recargar.")
				appCtx.StandbyWakeupTimer.Stop()
				appCtx.StandbyWakeupTimer = nil
			}
			appCtx.StandbyMutex.Unlock()

			appCtx.Scheduler.Stop()
			logrus.Info("WATCHER: Tareas antiguas detenidas y temporizador de reactivación cancelado.")
		} else {
			logrus.Warn("WATCHER: El planificador no estaba inicializado al intentar detener tareas.")
			return
		}
		// Start se llama aquí, luego scheduleTasks decidirá si debe permanecer activo o entrar en espera
		appCtx.Scheduler.Start()
		logrus.Info("WATCHER: Planificador (re)iniciado.")
		scheduleTasks(appCtx) // scheduleTasks ahora maneja la lógica de espera
		logrus.Info("WATCHER: Todas las tareas re-planificadas según la nueva configuración.")
	} else {
		logrus.Info("WATCHER: config.json modificado pero sin cambios detectados en el contenido relevante.")
	}
}

func watchConfig(appCtx *appcontext.AppContext) {
	var err error
	configWatcher, err = fsnotify.NewWatcher()
	if err != nil {
		logrus.WithError(err).Error("Error al crear el watcher de configuración. La recarga automática estará desactivada.")
		return
	}
	go func() {
		for {
			select {
			case event, ok := <-configWatcher.Events:
				if !ok {
					logrus.Warn("Canal de eventos del watcher de configuración cerrado.")
					return
				}
				if (event.Op.Has(fsnotify.Write) || event.Op.Has(fsnotify.Create)) && event.Name == "config.json" {
					logrus.Infof("WATCHER: Detectado evento de escritura/creación para config.json: %s", event.Op.String())
					reloadMutex.Lock()
					if !reloadScheduled {
						reloadScheduled = true
						reloadMutex.Unlock()
						time.AfterFunc(reloadDebounce, func() {
							reloadConfigAndReschedule(appCtx)
							reloadMutex.Lock()
							reloadScheduled = false
							reloadMutex.Unlock()
						})
						logrus.Debugf("WATCHER: Recarga de configuración programada en %v", reloadDebounce)
					} else {
						reloadMutex.Unlock()
						logrus.Debug("WATCHER: Evento de escritura ignorado, recarga ya programada (debounce).")
					}
				}
			case err, ok := <-configWatcher.Errors:
				if !ok {
					logrus.Warn("Canal de errores del watcher de configuración cerrado.")
					return
				}
				logrus.WithError(err).Error("Error recibido del watcher de configuración.")
			}
		}
	}()
	err = configWatcher.Add("config.json")
	if err != nil {
		logrus.WithError(err).Error("Error al añadir config.json al watcher. La recarga automática estará desactivada.")
		configWatcher.Close()
		configWatcher = nil
	} else {
		logrus.Info("Watcher iniciado para config.json. Los cambios se detectarán automáticamente.")
	}
}

// printPayoutSummary is now replaced by ui.PrintFinalReport
/*
func printPayoutSummary(appCtx *appcontext.AppContext, programName, programID, runType string) {
	// ... old content ...
}
*/

func scheduleTasks(appCtx *appcontext.AppContext) {
	logrus.Info("Planificando tareas de cálculo y pago...")
	scheduledCount := 0
	for _, program := range appCtx.Config.RewardPrograms {
		isLPEnabled := isLiquidityProgramEnabled(program.LiquidityProgram)
		isHPEnabled := isHoldingProgramEnabled(program.HoldingProgram)
		isProgramTrulyActive := program.IsActive && (isLPEnabled || isHPEnabled)

		if isProgramTrulyActive {
			programForRun := program                   // Use a new variable for the closure
			taskID := programForRun.ProgramID + "_run" // Combined task ID
			appCtx.Scheduler.AddTask(
				taskID,
				programForRun.PayoutFrequency, // Use PayoutFrequency for the combined task
				func() {
					appCtx.ExecutionLock.Lock()
					defer appCtx.ExecutionLock.Unlock()
					logrus.Infof("LOCK ACQUIRED for combined task: %s", programForRun.ProgramID)

					// --- Start Calculation Logic ---
					currentConfigCalc := appCtx.Config
					var latestProgramDetailsCalc models.RewardProgram
					foundCalc := false
					for _, p := range currentConfigCalc.RewardPrograms {
						if p.ProgramID == programForRun.ProgramID {
							latestProgramDetailsCalc = p
							foundCalc = true
							break
						}
					}
					if !foundCalc {
						logrus.Errorf("Program %s no encontrado en la configuración actual para cálculo. Saltando.", programForRun.ProgramID)
						return
					}
					lpEnabledCalc := isLiquidityProgramEnabled(latestProgramDetailsCalc.LiquidityProgram)
					hpEnabledCalc := isHoldingProgramEnabled(latestProgramDetailsCalc.HoldingProgram)
					if !latestProgramDetailsCalc.IsActive || (!lpEnabledCalc && !hpEnabledCalc) {
						logrus.Infof("Programa %s ya no está activo para cálculo. Saltando.", latestProgramDetailsCalc.ProgramID)
						return
					}
					logrus.Infof("Ejecutando cálculo de recompensas para: %s (%s) usando cuenta: %s...", latestProgramDetailsCalc.ProjectName, latestProgramDetailsCalc.ProgramID, latestProgramDetailsCalc.DistributionAccountPublicKey[:12])
					// Capture skippedDetails and counts from CalculateRewards
					_, skippedCalcDetails, initialConsideredScheduled, eligibleScheduled, errCalc := appCtx.Calculator.CalculateRewards(latestProgramDetailsCalc)
					if errCalc != nil {
						logrus.WithFields(logrus.Fields{"program_id": latestProgramDetailsCalc.ProgramID, "project": latestProgramDetailsCalc.ProjectName, "error": errCalc}).Error("Error durante el cálculo de recompensas")
						// If calculation fails, we might want to create a minimal report to show skips if any, or just log.
						// For now, if calc fails, payout won't run, so we won't have a full PayoutExecutor report.
						// Consider creating a basic report here if errCalc != nil and skippedCalcDetails is not empty.
					} else {
						logrus.Infof("Cálculo de recompensas completado para: %s (%s)", latestProgramDetailsCalc.ProjectName, latestProgramDetailsCalc.ProgramID)
					}
					// --- End Calculation Logic ---

					// --- Start Payout Logic ---
					currentConfigPayout := appCtx.Config // Re-fetch config in case it changed during a long calculation
					var latestProgramDetailsPayout models.RewardProgram
					foundPayout := false
					for _, p := range currentConfigPayout.RewardPrograms {
						if p.ProgramID == programForRun.ProgramID {
							latestProgramDetailsPayout = p
							foundPayout = true
							break
						}
					}
					if !foundPayout {
						logrus.Errorf("Program %s no encontrado en la configuración actual para pago. Saltando.", programForRun.ProgramID)
						return
					}
					lpEnabledPayout := isLiquidityProgramEnabled(latestProgramDetailsPayout.LiquidityProgram)
					hpEnabledPayout := isHoldingProgramEnabled(latestProgramDetailsPayout.HoldingProgram)

					if !latestProgramDetailsPayout.IsActive || (!lpEnabledPayout && !hpEnabledPayout) {
						logrus.Infof("Programa %s ya no está activo para pago. Saltando.", latestProgramDetailsPayout.ProgramID)
						return
					}
					if latestProgramDetailsPayout.DistributionAccountSecretKey == "" {
						logrus.Errorf("Clave secreta para %s (%s) no encontrada. Saltando pago.", latestProgramDetailsPayout.ProjectName, latestProgramDetailsPayout.ProgramID)
						return
					}

					logrus.Infof("Ejecutando pagos de recompensas para: %s (%s) desde cuenta: %s...", latestProgramDetailsPayout.ProjectName, latestProgramDetailsPayout.ProgramID, latestProgramDetailsPayout.DistributionAccountPublicKey[:12])
					appCtx.PayoutExecutor.ClearLastTransactionHashes()
					pendingRewardsScheduled := appCtx.PayoutsCache.GetRewards(latestProgramDetailsPayout.ProgramID)
					unpaidRewardsScheduledExist := false
					for _, r := range pendingRewardsScheduled {
						if !r.Paid {
							unpaidRewardsScheduledExist = true
							break
						}
					}
					if !unpaidRewardsScheduledExist {
						logrus.Infof("No hay recompensas pendientes de pago para %s en esta ejecución.", latestProgramDetailsPayout.ProjectName)
						// Consider if a minimal report should still be shown or logged
						// For now, if no unpaid, we don't call ExecutePayouts, so no FinalReport to print.
						// If ExecutePayouts was called and returned a report indicating no payouts, that would be printed.
						// However, we might still want to show calculation skips if any.
						// Let's assume if no unpaid rewards, we still want to show a report if there were calc skips.
						// This part needs careful thought on what to display if payouts are skipped.
						// For now, if no unpaid rewards, we create a minimal report with calc skips.
						minimalReport := models.FinalReport{
							ProgramSummary: models.ProgramExecutionSummary{
								ProgramID:                   latestProgramDetailsPayout.ProgramID,
								ProgramName:                 latestProgramDetailsPayout.ProjectName,
								RewardAsset:                 latestProgramDetailsPayout.RewardAsset,
								ExecutionStartTime:          time.Now(), // Or a more relevant start time
								Status:                      "NO_UNPAID_REWARDS_TO_PROCESS",
								TotalParticipantsConsidered: initialConsideredScheduled,
								TotalParticipantsEligible:   eligibleScheduled,
							},
							CalculationSkips: skippedCalcDetails, // Add calc skips
						}
						minimalReport.ProgramSummary.ExecutionEndTime = time.Now()
						ui.PrintFinalReport(minimalReport, appCtx.Config.Network)
						return
					}

					payoutExecReport, errPayout := appCtx.PayoutExecutor.ExecutePayouts(appCtx.Config, latestProgramDetailsPayout)
					if errPayout != nil {
						logrus.WithFields(logrus.Fields{"program_id": latestProgramDetailsPayout.ProgramID, "project": latestProgramDetailsPayout.ProjectName, "error": errPayout}).Error("Error general durante la ejecución de pagos")
					} else {
						logrus.Infof("Proceso de ejecución de pagos completado para: %s (%s)", latestProgramDetailsPayout.ProjectName, latestProgramDetailsPayout.ProgramID)
					}
					// Combine calculation skips with the payout execution report
					payoutExecReport.CalculationSkips = skippedCalcDetails
					// Populate participant counts from calculation phase
					payoutExecReport.ProgramSummary.TotalParticipantsConsidered = initialConsideredScheduled
					payoutExecReport.ProgramSummary.TotalParticipantsEligible = eligibleScheduled
					
					ui.PrintFinalReport(payoutExecReport, appCtx.Config.Network) // Use new summary printer
					// Log ProgramSummary as structured JSON for monitoring
					logrus.WithFields(logrus.Fields{
						"program_id":     payoutExecReport.ProgramSummary.ProgramID,
						"program_name":   payoutExecReport.ProgramSummary.ProgramName,
						"status":         payoutExecReport.ProgramSummary.Status,
						"start_time":     payoutExecReport.ProgramSummary.ExecutionStartTime,
						"end_time":       payoutExecReport.ProgramSummary.ExecutionEndTime,
						"total_calc":     payoutExecReport.ProgramSummary.TotalAmountCalculated,
						"total_dist":     payoutExecReport.ProgramSummary.TotalAmountDistributed,
						"wallets_paid":   payoutExecReport.ProgramSummary.UniqueWalletsPaid,
						"attempted_pmt":  payoutExecReport.ProgramSummary.TotalPaymentsAttempted,
						"successful_pmt": payoutExecReport.ProgramSummary.TotalPaymentsSuccessful,
						"failed_pmt":     payoutExecReport.ProgramSummary.TotalPaymentsFailed,
						"calc_skips":     len(payoutExecReport.CalculationSkips),
					}).Info("Program execution cycle summary (structured)")
					// --- End Payout Logic ---
					logrus.Infof("LOCK RELEASED for combined task: %s", programForRun.ProgramID)
				},
			)
			logrus.Infof("Tarea combinada (cálculo y pago) '%s' planificada con frecuencia '%s'.", taskID, programForRun.PayoutFrequency)
			scheduledCount++
		} else {
			logrus.Debugf("Programa '%s' (%s) no está activo o no tiene subprogramas (LP/Holding) habilitados. No se planifican tareas.", program.ProjectName, program.ProgramID)
		}
	}
	logrus.Infof("Planificación de tareas completada. %d tareas combinadas (cálculo/pago) planificadas para programas activos.", scheduledCount)

	// --- Inicio: Lógica de Espera Inteligente ---
	if appCtx.Scheduler != nil {
		// Cancelar cualquier temporizador de reactivación anterior
		appCtx.StandbyMutex.Lock()
		if appCtx.StandbyWakeupTimer != nil {
			logrus.Debug("Cancelando temporizador de reactivación anterior antes de evaluar el nuevo estado.")
			appCtx.StandbyWakeupTimer.Stop()
			appCtx.StandbyWakeupTimer = nil
		}
		appCtx.StandbyMutex.Unlock()

		if scheduledCount == 0 {
			// No hay tareas, detener el planificador
			logrus.Warn("No hay tareas activas programadas. Deteniendo el planificador.")
			appCtx.Scheduler.Stop()
		} else {
			// Hay tareas, encontrar la próxima ejecución
			tasks := appCtx.Scheduler.GetTasks() // Usar GetTasks() que devuelve []scheduler.Task
			var earliestNextRun time.Time
			first := true
			for _, task := range tasks { // Iterar sobre las tareas obtenidas
				// Asegurarse de que NextRun no sea Zero y sea válida
				if !task.NextRun.IsZero() {
					if first || task.NextRun.Before(earliestNextRun) {
						earliestNextRun = task.NextRun
						first = false
					}
				}
			}

			// Continuar solo si encontramos una próxima ejecución válida
			if !first && !earliestNextRun.IsZero() { // 'first' será false si encontramos al menos una tarea válida
				now := time.Now()
				durationUntilNext := earliestNextRun.Sub(now)
				standbyThreshold := 15 * time.Minute
				wakeUpMargin := 1 * time.Minute // Margen para despertar antes

				logrus.Infof("Próxima tarea programada en: %v (%s)", durationUntilNext, earliestNextRun.Format(time.RFC3339))

				if durationUntilNext > standbyThreshold {
					// Entrar en modo espera
					logrus.Warnf("La próxima tarea está a más de %v. Entrando en modo de espera.", standbyThreshold)
					appCtx.Scheduler.Stop() // Detener cron

					wakeUpDelay := durationUntilNext - wakeUpMargin
					if wakeUpDelay < 0 {
						wakeUpDelay = 0 // No puede ser negativo
					}

					logrus.Infof("Programando reactivación del planificador en %v.", wakeUpDelay)

					appCtx.StandbyMutex.Lock()
					appCtx.StandbyWakeupTimer = time.AfterFunc(wakeUpDelay, func() {
						logrus.Warn("Temporizador de reactivación disparado. Iniciando planificador...")
						appCtx.Scheduler.Start()
						logrus.Info("Planificador reactivado desde el modo de espera.")
						// Limpiar el temporizador después de disparar
						appCtx.StandbyMutex.Lock()
						appCtx.StandbyWakeupTimer = nil
						appCtx.StandbyMutex.Unlock()
					})
					appCtx.StandbyMutex.Unlock()

				} else {
					// La próxima tarea está cerca, asegurarse de que el planificador esté activo
					logrus.Infof("La próxima tarea está dentro de %v. Asegurando que el planificador esté activo.", standbyThreshold)
					// Start es idempotente en robfig/cron v3, llamarlo asegura que esté corriendo
					appCtx.Scheduler.Start()
				}
			} else {
				// No se encontró próxima ejecución (raro si scheduledCount > 0)
				logrus.Warn("Se programaron tareas, pero no se pudo determinar la próxima hora de ejecución. Asegurando que el planificador esté activo.")
				appCtx.Scheduler.Start()
			}
		}
	} else {
		logrus.Error("Intento de gestionar el estado del planificador, pero appCtx.Scheduler es nil.")
	}
	// --- Fin: Lógica de Espera Inteligente ---
}

func initialRunPrograms(appCtx *appcontext.AppContext) {
	logrus.Debug("Entrando a initialRunPrograms...")
	programCount := 0
	for _, program := range appCtx.Config.RewardPrograms {
		isLPEnabled := isLiquidityProgramEnabled(program.LiquidityProgram)
		isHPEnabled := isHoldingProgramEnabled(program.HoldingProgram)
		isProgramTrulyActive := program.IsActive && (isLPEnabled || isHPEnabled)

		if isProgramTrulyActive {
			programCount++
			logrus.Infof("[INITIAL RUN] Procesando programa activo: %s (%s)", program.ProjectName, program.ProgramID)

			var skippedCalcDetailsInitial []models.CalculationSkippedDetail // Declare here to be accessible by both funcs
			var initialConsideredCountInitial, eligibleCountInitial int      // Declare counts here
			
			func(prog models.RewardProgram) {
				appCtx.ExecutionLock.Lock()
				defer appCtx.ExecutionLock.Unlock()
				logrus.Infof("[INITIAL RUN] LOCK ACQUIRED for calculation: %s", prog.ProgramID)
				logrus.Infof("[INITIAL RUN] Ejecutando cálculo de recompensas para: %s (%s)", prog.ProjectName, prog.ProgramID)
				var errCalc error
				// Correctly capture all 5 return values
				_, skippedCalcDetailsInitial, initialConsideredCountInitial, eligibleCountInitial, errCalc = appCtx.Calculator.CalculateRewards(prog)
				if errCalc != nil {
					logrus.WithFields(logrus.Fields{"program_id": prog.ProgramID, "project": prog.ProjectName, "error": errCalc}).Error("[INITIAL RUN] Error durante el cálculo de recompensas")
				} else {
					logrus.Infof("[INITIAL RUN] Cálculo de recompensas completado para: %s (%s)", prog.ProjectName, prog.ProgramID)
				}
				logrus.Infof("[INITIAL RUN] LOCK RELEASED for calculation: %s", prog.ProgramID)
			}(program)

			func(prog models.RewardProgram) {
				appCtx.ExecutionLock.Lock()
				defer appCtx.ExecutionLock.Unlock()
				logrus.Infof("[INITIAL RUN] LOCK ACQUIRED for payout: %s", prog.ProgramID)
				if prog.DistributionAccountSecretKey == "" {
					logrus.Errorf("[INITIAL RUN] Clave secreta para el programa %s (%s) no encontrada. Saltando pago inicial.", prog.ProjectName, prog.ProgramID)
					return
				}
				logrus.Infof("[INITIAL RUN] Ejecutando pagos de recompensas para: %s (%s)", prog.ProjectName, prog.ProgramID)
				appCtx.PayoutExecutor.ClearLastTransactionHashes()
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
					// Still print summary in case previous runs had issues or for consistency
					// If no unpaid, ExecutePayouts is not called.
					// Create a minimal report with calculation skips.
					minimalReportInitial := models.FinalReport{
						ProgramSummary: models.ProgramExecutionSummary{
							ProgramID:                   prog.ProgramID,
							ProgramName:                 prog.ProjectName,
							RewardAsset:                 prog.RewardAsset,
							ExecutionStartTime:          time.Now(), // Or a more relevant start time
							Status:                      "NO_UNPAID_REWARDS_TO_PROCESS",
							TotalParticipantsConsidered: initialConsideredCountInitial,
							TotalParticipantsEligible:   eligibleCountInitial,
						},
						CalculationSkips: skippedCalcDetailsInitial, // Add calc skips
					}
					minimalReportInitial.ProgramSummary.ExecutionEndTime = time.Now()
					ui.PrintFinalReport(minimalReportInitial, appCtx.Config.Network)
					return
				}

				payoutExecReportInitial, err := appCtx.PayoutExecutor.ExecutePayouts(appCtx.Config, prog)
				if err != nil {
					logrus.WithFields(logrus.Fields{"program_id": prog.ProgramID, "project": prog.ProjectName, "error": err}).Error("[INITIAL RUN] Error general durante la ejecución de pagos")
				} else {
					logrus.Infof("[INITIAL RUN] Proceso de ejecución de pagos completado para: %s (%s)", prog.ProjectName, prog.ProgramID)
				}
				// Combine calculation skips with the payout execution report
				payoutExecReportInitial.CalculationSkips = skippedCalcDetailsInitial
				// Populate participant counts from calculation phase
				payoutExecReportInitial.ProgramSummary.TotalParticipantsConsidered = initialConsideredCountInitial
				payoutExecReportInitial.ProgramSummary.TotalParticipantsEligible = eligibleCountInitial
				ui.PrintFinalReport(payoutExecReportInitial, appCtx.Config.Network) // Use new summary printer
				// Log ProgramSummary as structured JSON for monitoring
				logrus.WithFields(logrus.Fields{
					"program_id":     payoutExecReportInitial.ProgramSummary.ProgramID,
					"program_name":   payoutExecReportInitial.ProgramSummary.ProgramName,
					"status":         payoutExecReportInitial.ProgramSummary.Status,
					"start_time":     payoutExecReportInitial.ProgramSummary.ExecutionStartTime,
					"end_time":       payoutExecReportInitial.ProgramSummary.ExecutionEndTime,
					"total_calc":     payoutExecReportInitial.ProgramSummary.TotalAmountCalculated,
					"total_dist":     payoutExecReportInitial.ProgramSummary.TotalAmountDistributed,
					"wallets_paid":   payoutExecReportInitial.ProgramSummary.UniqueWalletsPaid,
					"attempted_pmt":  payoutExecReportInitial.ProgramSummary.TotalPaymentsAttempted,
					"successful_pmt": payoutExecReportInitial.ProgramSummary.TotalPaymentsSuccessful,
					"failed_pmt":     payoutExecReportInitial.ProgramSummary.TotalPaymentsFailed,
					"calc_skips":     len(payoutExecReportInitial.CalculationSkips),
				}).Info("[INITIAL RUN] Program execution cycle summary (structured)")
				logrus.Infof("[INITIAL RUN] LOCK RELEASED for payout: %s", prog.ProgramID)
			}(program)
		} else {
			logrus.Debugf("[INITIAL RUN] Programa '%s' (%s) no está activo. Saltando ciclo inicial.", program.ProjectName, program.ProgramID)
		}
	}
	if programCount == 0 {
		logrus.Info("[INITIAL RUN] No se encontraron programas activos para ejecutar el ciclo inicial.")
	}
	logrus.Debug("Saliendo de initialRunPrograms...")
}
