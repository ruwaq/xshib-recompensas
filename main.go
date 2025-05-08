// main.go - Punto de entrada del sistema de recompensas Stellar
package main

import (
	"encoding/json"
	"fmt" // Still needed for cleanup logging
	"io"
	"os"
	"os/signal"
	"strings" // Added for string manipulation in summary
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
	payoutExecutorInstance := rewards.NewPayoutExecutor(cfg, horizonClientGetter, payoutsCacheInstance)
	schedulerInstance := scheduler.NewScheduler()

	// Initialize globalAppCtx
	globalAppCtx = &appcontext.AppContext{
		Config:         cfg, // Initial config
		Calculator:     calculatorInstance,
		PayoutExecutor: payoutExecutorInstance,
		Scheduler:      schedulerInstance,
		PayoutsCache:   payoutsCacheInstance,
		LogFile:        logFile,
	}

	logrus.Info("Iniciando ciclo inicial de cálculo y pago inmediato...")
	initialRunPrograms(globalAppCtx) // Run once immediately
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
	return hp.Enabled && (hp.MinBalance > 0 || hp.DurationDays > 0)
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
		appCtx.PayoutExecutor.UpdateConfig(appCtx.Config)
		logrus.Info("WATCHER: Servicios actualizados con la nueva configuración.")

		if appCtx.Scheduler != nil {
			appCtx.Scheduler.Stop() 
			logrus.Info("WATCHER: Tareas antiguas detenidas.")
		} else {
			logrus.Warn("WATCHER: El planificador no estaba inicializado al intentar detener tareas.")
			return 
		}
		appCtx.Scheduler.Start()
		logrus.Info("WATCHER: Planificador (re)iniciado.")
		scheduleTasks(appCtx) 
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

// printPayoutSummary imprime un resumen de la ejecución de pagos.
func printPayoutSummary(appCtx *appcontext.AppContext, programName, programID, runType string) {
	totalDistributed, uniqueWalletsPaid := appCtx.PayoutExecutor.GetPayoutSummary()
	failedPayouts := appCtx.PayoutExecutor.GetFailedPayouts()
	successfulTxHashes := appCtx.PayoutExecutor.GetLastTransactionHashes()

	// Logrus for detailed file logging
	logFields := logrus.Fields{
		"program_name":        programName,
		"program_id":          programID,
		"run_type":            runType,
		"total_distributed":   fmt.Sprintf("%.7f", totalDistributed),
		"unique_wallets_paid": uniqueWalletsPaid,
		"successful_tx_count": len(successfulTxHashes),
		"failed_payout_count": len(failedPayouts),
	}
	logrus.WithFields(logFields).Info("Resumen de Ejecución de Pagos")

	// fmt.Printf for clear console output
	fmt.Printf("\n%s--- Resumen de Pagos para: %s (%s) [%s] ---%s\n", ColorBold, programName, programID, strings.ToUpper(runType), ColorReset)
	fmt.Printf("%s  Total Distribuido: %s%.7f%s\n", ColorGreen, ColorBold, totalDistributed, ColorReset)
	fmt.Printf("%s  Billeteras Únicas Pagadas: %s%d%s\n", ColorGreen, ColorBold, uniqueWalletsPaid, ColorReset)

	if len(successfulTxHashes) > 0 {
		fmt.Printf("%s  Transacciones Exitosas (%d):%s\n", ColorGreen, len(successfulTxHashes), ColorReset)
		for i, txHash := range successfulTxHashes {
			link := stellar.GetStellarExplorerLink(txHash, appCtx.Config.Network)
			fmt.Printf("    %sTx %d:%s %s%s%s (%s)\n", ColorCyan, i+1, ColorReset, ColorYellow, txHash, ColorReset, link)
		}
	} else {
		// Only print "no successful transactions" if there were payouts attempted but none succeeded.
		// If GetRewards was empty, PayoutExecutor might not even run.
		// We can infer if payouts were attempted if totalDistributed is 0 AND (uniqueWalletsPaid is 0 AND len(failedPayouts) > 0)
		// Or more simply, if there were payouts to process initially.
		// This check is tricky here without knowing if ExecutePayouts was called with non-empty rewards.
		// For now, just state no successful TXs if the list is empty.
		fmt.Printf("%s  Transacciones Exitosas: %s0%s\n", ColorYellow, ColorBold, ColorReset)
	}

	if len(failedPayouts) > 0 {
		fmt.Printf("%s  Pagos Fallidos Persistentemente (%d):%s\n", ColorRed, len(failedPayouts), ColorReset)
		logrus.Warnf("[%s] %d pagos fallidos persistentemente para %s (%s)", strings.ToUpper(runType), len(failedPayouts), programName, programID)
		for _, fp := range failedPayouts {
			fmt.Printf("    %sCuenta:%s %s, %sMonto:%s %s\n", ColorRed, ColorReset, fp.Account, ColorRed, ColorReset, fp.Amount)
			logrus.Warnf("[%s] Fallo: Cuenta %s, Monto %s", strings.ToUpper(runType), fp.Account, fp.Amount)
		}
	} else {
		fmt.Printf("%s  Pagos Fallidos Persistentemente: %s0%s\n", ColorGreen, ColorBold, ColorReset)
	}
	fmt.Printf("%s----------------------------------------------------%s\n\n", ColorBold, ColorReset)
}

func scheduleTasks(appCtx *appcontext.AppContext) {
	logrus.Info("Planificando tareas de cálculo y pago...")
	scheduledCount := 0
	for _, program := range appCtx.Config.RewardPrograms {
		isLPEnabled := isLiquidityProgramEnabled(program.LiquidityProgram)
		isHPEnabled := isHoldingProgramEnabled(program.HoldingProgram)
		isProgramTrulyActive := program.IsActive && (isLPEnabled || isHPEnabled)

		if isProgramTrulyActive {
			programForCalc := program
			calcTaskID := programForCalc.ProgramID + "_calc"
			appCtx.Scheduler.AddTask(
				calcTaskID,
				programForCalc.CalculationFrequency,
				func() {
					appCtx.ExecutionLock.Lock()
					defer appCtx.ExecutionLock.Unlock()
					logrus.Infof("LOCK ACQUIRED for calculation task: %s", programForCalc.ProgramID)
					currentConfig := appCtx.Config 
					var latestProgramDetails models.RewardProgram
					found := false
					for _, p := range currentConfig.RewardPrograms { 
						if p.ProgramID == programForCalc.ProgramID {
							latestProgramDetails = p 
							found = true
							break
						}
					}
					if !found {
						logrus.Errorf("Program %s no encontrado en la configuración actual para la tarea de cálculo programada. Saltando.", programForCalc.ProgramID)
						return 
					}
					lpEnabled := isLiquidityProgramEnabled(latestProgramDetails.LiquidityProgram)
					hpEnabled := isHoldingProgramEnabled(latestProgramDetails.HoldingProgram)
					if !latestProgramDetails.IsActive || (!lpEnabled && !hpEnabled) {
						logrus.Infof("Programa %s ya no está activo en la configuración actual. Saltando tarea de cálculo programada.", latestProgramDetails.ProgramID)
						return 
					}
					logrus.Infof("Ejecutando cálculo de recompensas programado para: %s (%s) usando cuenta de distribución: %s...", latestProgramDetails.ProjectName, latestProgramDetails.ProgramID, latestProgramDetails.DistributionAccountPublicKey[:12])
					err := appCtx.Calculator.CalculateRewards(latestProgramDetails) 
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

			programForPayout := program
			payoutTaskID := programForPayout.ProgramID + "_payout"
			appCtx.Scheduler.AddTask(
				payoutTaskID,
				programForPayout.PayoutFrequency,
				func() {
					appCtx.ExecutionLock.Lock()
					defer appCtx.ExecutionLock.Unlock()
					logrus.Infof("LOCK ACQUIRED for payout task: %s", programForPayout.ProgramID)
					currentConfig := appCtx.Config 
					var latestProgramDetails models.RewardProgram
					found := false
					for _, p := range currentConfig.RewardPrograms { 
						if p.ProgramID == programForPayout.ProgramID {
							latestProgramDetails = p 
							found = true
							break
						}
					}
					if !found {
						logrus.Errorf("Programa %s no encontrado en la configuración actual para la tarea de pago programada. Saltando.", programForPayout.ProgramID)
						return 
					}
					lpEnabled := isLiquidityProgramEnabled(latestProgramDetails.LiquidityProgram)
					hpEnabled := isHoldingProgramEnabled(latestProgramDetails.HoldingProgram)
					if !latestProgramDetails.IsActive || (!lpEnabled && !hpEnabled) {
						logrus.Infof("Programa %s ya no está activo en la configuración actual. Saltando tarea de pago programada.", latestProgramDetails.ProgramID)
						return 
					}
					if latestProgramDetails.DistributionAccountSecretKey == "" {
						logrus.Errorf("Clave secreta para el programa %s (%s) no encontrada en la configuración cargada. Saltando tarea de pago programada.", latestProgramDetails.ProjectName, latestProgramDetails.ProgramID)
						return 
					}
					logrus.Infof("Ejecutando pagos de recompensas programados para: %s (%s) desde cuenta de distribución: %s...", latestProgramDetails.ProjectName, latestProgramDetails.ProgramID, latestProgramDetails.DistributionAccountPublicKey[:12])
					appCtx.PayoutExecutor.ClearLastTransactionHashes() 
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
						// Still print summary in case previous runs had issues that are now resolved or if user wants to see "0 payouts"
						printPayoutSummary(appCtx, latestProgramDetails.ProjectName, latestProgramDetails.ProgramID, "Scheduled Run")
						return 
					}
					err := appCtx.PayoutExecutor.ExecutePayouts(latestProgramDetails) 
					if err != nil {
						logrus.WithFields(logrus.Fields{"program_id": latestProgramDetails.ProgramID, "project": latestProgramDetails.ProjectName, "error": err}).Error("Error general durante la ejecución de pagos programados")
					} else {
						logrus.Infof("Proceso de ejecución de pagos programados completado para: %s (%s)", latestProgramDetails.ProjectName, latestProgramDetails.ProgramID)
						// Summary is now printed by the dedicated function
					}
					printPayoutSummary(appCtx, latestProgramDetails.ProjectName, latestProgramDetails.ProgramID, "Scheduled Run")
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
			func(prog models.RewardProgram) { 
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
					printPayoutSummary(appCtx, prog.ProjectName, prog.ProgramID, "Initial Run")
					return 
				}
				err := appCtx.PayoutExecutor.ExecutePayouts(prog)
				if err != nil {
					logrus.WithFields(logrus.Fields{"program_id": prog.ProgramID, "project": prog.ProjectName, "error": err}).Error("[INITIAL RUN] Error general durante la ejecución de pagos")
				} else {
					logrus.Infof("[INITIAL RUN] Proceso de ejecución de pagos completado para: %s (%s)", prog.ProjectName, prog.ProgramID)
					// Summary is now printed by the dedicated function
				}
				printPayoutSummary(appCtx, prog.ProjectName, prog.ProgramID, "Initial Run")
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
