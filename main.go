// main.go - Punto de entrada del sistema de recompensas Stellar
package main

import (
	"encoding/json"
	"fmt" // Still needed for cleanup logging
	"io"
	"os"
	"os/signal"
	"strings" // Re-added for countdown display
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
	"github.com/munay/xshib-rewards-system/ui"      // Import for PrintFinalReport
	"github.com/munay/xshib-rewards-system/utils"   // For CalculatePayoutsPerDay and ParsePercentage
	"github.com/shopspring/decimal"                 // For precise arithmetic

	"github.com/fsnotify/fsnotify" // Added for file watching
	"github.com/sirupsen/logrus"
)

// Global instances
var (
	globalAppCtx        *appcontext.AppContext
	configWatcher       *fsnotify.Watcher // Added watcher instance
	reloadScheduled     bool              // Flag to debounce reloads
	reloadMutex         sync.Mutex        // Mutex to protect reloadScheduled flag
	reloadDebounce      = 2 * time.Second // Debounce duration
	initialRunOnce      sync.Once         // To ensure initialRunPrograms runs only once
	stopCountdownChan   chan struct{}     // Channel to signal countdown goroutine to stop
	countdownMutex      sync.Mutex        // To protect access to stopCountdownChan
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

	// appCtxProvider function
	appCtxProvider := func() interface{} {
		// This function needs to return an interface that scheduler.NewScheduler can use
		// to get Config and PayoutExecutor.
		// We need to ensure globalAppCtx is initialized before scheduler.NewScheduler is called,
		// or pass the necessary components directly if globalAppCtx isn't ready.
		// For now, assuming globalAppCtx will be ready or we adjust initialization order.
		// Let's ensure globalAppCtx is initialized first, then scheduler.
		return globalAppCtx
	}

	// Initialize globalAppCtx first
	globalAppCtx = &appcontext.AppContext{
		Config:         cfg,
		Calculator:     calculatorInstance,
		PayoutExecutor: payoutExecutorInstance,
		// Scheduler will be set after its initialization
		PayoutsCache:   payoutsCacheInstance,
		LogFile:        logFile,
	}

	// Now initialize schedulerInstance using the provider
	// The provider will return the globalAppCtx which now has Config and PayoutExecutor
	schedulerInstance := scheduler.NewScheduler(appCtxProvider)
	globalAppCtx.Scheduler = schedulerInstance // Assign scheduler to globalAppCtx

	// Original globalAppCtx initialization (now split)
	/*
	globalAppCtx = &appcontext.AppContext{
		Config:         cfg,
		Calculator:     calculatorInstance,
		PayoutExecutor: payoutExecutorInstance,
		Scheduler:      schedulerInstance, // This was the original line
		PayoutsCache:   payoutsCacheInstance,
		LogFile:        logFile,
	}
	*/
	// The rest of the main function continues here
	initialRunOnce.Do(func() {
		logrus.Info("Ejecutando ciclo inicial de cálculo y pago inmediato para todos los programas activos (SOLO UNA VEZ POR INICIO DE APP)...")
		initialRunPrograms(globalAppCtx) // Runs reward programs
		logrus.Info("Ciclo inicial de cálculo y pago inmediato (una sola vez) para programas de recompensa completado.")

		// Also perform an initial daily burn if enabled
		if globalAppCtx.Config != nil && globalAppCtx.Config.BurnConfig.DailyBurn.Enabled {
			logrus.Info("Ejecutando quema diaria inicial de tokens (SOLO UNA VEZ POR INICIO DE APP)...")
			dailyBurnSummary, err := globalAppCtx.PayoutExecutor.PerformDailyBurn(globalAppCtx.Config)
			if err != nil {
				logrus.WithError(err).Error("[INITIAL RUN] Error durante la quema diaria inicial de tokens.")
			}
			if dailyBurnSummary != nil {
				globalAppCtx.AddDailyBurnSummary(*dailyBurnSummary) // Store its summary
				logrus.WithFields(logrus.Fields{
					"status": dailyBurnSummary.Status,
					"amount": dailyBurnSummary.AmountBurned,
					"tx":     dailyBurnSummary.TransactionID,
				}).Info("[INITIAL RUN] Intento de quema diaria inicial procesado.")
			}
		} else {
			logrus.Info("[INITIAL RUN] La quema diaria inicial de tokens está deshabilitada o la configuración no está disponible.")
		}
	})

	globalAppCtx.Scheduler.Start()
	logrus.Info("Planificador de tareas iniciado")

	scheduleTasks(globalAppCtx) // Schedule tasks for subsequent runs

	go watchConfig(globalAppCtx) // Start watching config file in the background

	cmd.Execute(globalAppCtx)
}

// Define GetConfig, GetPayoutExecutor, GetPayoutsCache methods on AppContext if they don't exist,
// or ensure the interface assertion in scheduler.go matches existing methods.
// For scheduler.go, the interface looks for:
// GetConfig() *config.Config
// GetPayoutExecutor() *rewards.PayoutExecutor
// GetPayoutsCache() *models.PayoutsCache

// Add these getter methods to appcontext.AppContext if not present
// File: appcontext/context.go
/*
func (ac *AppContext) GetConfig() *config.Config {
	return ac.Config
}

func (ac *AppContext) GetPayoutExecutor() *rewards.PayoutExecutor {
	return ac.PayoutExecutor
}

func (ac *AppContext) GetPayoutsCache() *models.PayoutsCache {
	return ac.PayoutsCache
}
*/

// Corrected: The logInitialConfigDebug function starts here.
// The duplicated block above this comment was the source of the syntax error.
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

	// Stop any active countdown
	countdownMutex.Lock()
	if stopCountdownChan != nil {
		close(stopCountdownChan)
		stopCountdownChan = nil
		fmt.Printf("\r%s\n", strings.Repeat(" ", 50)) // Clear countdown line
		logrus.Info("Countdown goroutine signaled to stop during cleanup.")
	}
	countdownMutex.Unlock()

	logrus.Info("Limpieza completada.")
}

// displayCountdown shows a real-time countdown to the nextRunTime.
func displayCountdown(nextRunTime time.Time, stopChan <-chan struct{}) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	// Clear line once at the start in case of previous partial output
	fmt.Printf("\r%s\r", strings.Repeat(" ", 60)) 

	for {
		select {
		case <-ticker.C:
			remaining := time.Until(nextRunTime)
			if remaining <= 0 {
				fmt.Printf("\r%s%s*** INICIANDO CICLO AHORA ***%s%s\n", ColorBold, ColorGreen, ColorReset, strings.Repeat(" ", 20)) // Clear line and print
				return
			}
			// \r moves cursor to beginning of line. Print spaces to clear previous output.
			fmt.Printf("\r%sPróximo ciclo en: %s%s%s %s", ColorCyan, ColorBold, utils.FormatDuration(remaining), ColorReset+ColorCyan, strings.Repeat(" ", 5))
		case <-stopChan:
			fmt.Printf("\r%s\n", strings.Repeat(" ", 60)) // Clear the countdown line
			logrus.Debug("Countdown display goroutine stopped.")
			return
		}
	}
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
			
			// Stop any active countdown before stopping scheduler
			countdownMutex.Lock()
			if stopCountdownChan != nil {
				close(stopCountdownChan)
				stopCountdownChan = nil
				fmt.Printf("\r%s\n", strings.Repeat(" ", 50)) // Clear countdown line
				logrus.Info("WATCHER: Countdown goroutine signaled to stop due to config reload.")
			}
			countdownMutex.Unlock()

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
					logrus.Infof("SCHEDULER_TASK_TRIGGER: Tarea %s (frecuencia configurada: %s) disparada por el planificador.", taskID, programForRun.PayoutFrequency)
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
					
					// --- Dynamic Payout Amount Calculation ---
					var currentCyclePayoutAmountDecimal decimal.Decimal
					var calcErrForCycleAmount error
					var numPayoutsToday int // Declarar numPayoutsToday aquí
					var errFreq error       // Declarar errFreq aquí también si se usa fuera del if/else

					totalDailyRewardDecimal, err := decimal.NewFromString(appCtx.Config.TotalDailyRewardAmount)
					if err != nil {
						logrus.WithError(err).Error("Error parsing TotalDailyRewardAmount from config")
						// Decide how to handle: skip this run, use a default, or make it fatal for all programs?
						// For now, log and potentially skip this program's calculation if amount is zero.
						currentCyclePayoutAmountDecimal = decimal.Zero
						calcErrForCycleAmount = fmt.Errorf("invalid TotalDailyRewardAmount: %w", err)
					}

					if calcErrForCycleAmount == nil {
						var groupPercentageDecimal decimal.Decimal
						var groupType string

						if latestProgramDetailsCalc.Type == "liquidity_pool" {
							groupType = "LP"
							groupPercentageDecimal, err = utils.ParsePercentage(appCtx.Config.GroupAllocations.LPPercentage)
						} else if latestProgramDetailsCalc.Type == "holding" {
							groupType = "Holder"
							groupPercentageDecimal, err = utils.ParsePercentage(appCtx.Config.GroupAllocations.HolderPercentage)
						} else {
							err = fmt.Errorf("unknown program type: %s", latestProgramDetailsCalc.Type)
						}

						if err != nil {
							logrus.WithError(err).WithField("program_id", latestProgramDetailsCalc.ProgramID).Error("Error parsing group allocation percentage")
							currentCyclePayoutAmountDecimal = decimal.Zero
							calcErrForCycleAmount = fmt.Errorf("invalid group allocation for program %s: %w", latestProgramDetailsCalc.ProgramID, err)
						}

						if calcErrForCycleAmount == nil {
							dailyAmountForGroup := totalDailyRewardDecimal.Mul(groupPercentageDecimal)
							
							totalWeightInGroup := decimal.Zero
							for _, prog := range appCtx.Config.RewardPrograms {
								if prog.IsActive && prog.Type == latestProgramDetailsCalc.Type {
									weight := decimal.NewFromFloat(prog.ProgramWeight)
									if weight.LessThanOrEqual(decimal.Zero) { // Default weight to 1 if 0 or not set
										weight = decimal.NewFromInt(1)
									}
									totalWeightInGroup = totalWeightInGroup.Add(weight)
								}
							}

							if totalWeightInGroup.IsZero() {
								logrus.WithField("group", groupType).Error("Total weight for group is zero, cannot allocate program share.")
								currentCyclePayoutAmountDecimal = decimal.Zero
								calcErrForCycleAmount = fmt.Errorf("total weight for group %s is zero", groupType)
							} else {
								programWeightDecimal := decimal.NewFromFloat(latestProgramDetailsCalc.ProgramWeight)
								if programWeightDecimal.LessThanOrEqual(decimal.Zero) {
									programWeightDecimal = decimal.NewFromInt(1)
								}
								programDailyShareDecimal := programWeightDecimal.Div(totalWeightInGroup).Mul(dailyAmountForGroup)

								numPayoutsToday, errFreq = utils.CalculatePayoutsPerDay(latestProgramDetailsCalc.PayoutFrequency) // Usar = en lugar de :=
								if errFreq != nil {
									logrus.WithError(errFreq).WithField("program_id", latestProgramDetailsCalc.ProgramID).Error("Error calculating payouts per day from frequency")
									currentCyclePayoutAmountDecimal = decimal.Zero
									calcErrForCycleAmount = fmt.Errorf("invalid frequency for program %s: %w", latestProgramDetailsCalc.ProgramID, errFreq)
									numPayoutsToday = -1 // Indicar error o valor no calculado
								} else if numPayoutsToday == 0 {
									logrus.WithField("program_id", latestProgramDetailsCalc.ProgramID).Error("Calculated payouts per day is zero, cannot determine cycle amount.")
									currentCyclePayoutAmountDecimal = decimal.Zero
									calcErrForCycleAmount = fmt.Errorf("payouts per day is zero for program %s", latestProgramDetailsCalc.ProgramID)
									// numPayoutsToday ya es 0 en este caso
								} else {
									currentCyclePayoutAmountDecimal = programDailyShareDecimal.Div(decimal.NewFromInt(int64(numPayoutsToday)))
								}
							}
						}
					}
					logrus.WithFields(logrus.Fields{
						"program_id":                      latestProgramDetailsCalc.ProgramID,
						"payout_frequency_used":           latestProgramDetailsCalc.PayoutFrequency,
						"calculated_payouts_per_day":      numPayoutsToday, 
						"total_daily_reward_config":       appCtx.Config.TotalDailyRewardAmount,
						"group_lp_percentage_config":      appCtx.Config.GroupAllocations.LPPercentage,
						"group_holder_percentage_config":  appCtx.Config.GroupAllocations.HolderPercentage,
						"program_weight_config":           latestProgramDetailsCalc.ProgramWeight,
						// "calculated_daily_amount_for_group": dailyAmountForGroup.String(), // Necesitaría dailyAmountForGroup aquí
						// "calculated_program_daily_share":  programDailyShareDecimal.String(), // Necesitaría programDailyShareDecimal aquí
						"calculated_cycle_payout_amount":  currentCyclePayoutAmountDecimal.String(),
						"error_in_cycle_amount_calc":      calcErrForCycleAmount, // Será nil si no hay error
					}).Info("DEBUG: Dynamic Payout Amount Calculation Details (Scheduled Task)")
					// --- End Dynamic Payout Amount Calculation ---

					// Capture skippedDetails and counts from CalculateRewards
					var skippedCalcDetails []models.CalculationSkippedDetail
					var initialConsideredScheduled, eligibleScheduled int
					var errCalc error

					if calcErrForCycleAmount != nil {
						// If there was an error calculating cycle amount, we can't proceed with reward calculation
						logrus.WithError(calcErrForCycleAmount).WithField("program_id", latestProgramDetailsCalc.ProgramID).Error("Skipping reward calculation due to error in determining cycle payout amount.")
						// Populate a minimal report or skip entirely. For now, we'll have an empty `rewards` list.
						skippedCalcDetails = append(skippedCalcDetails, models.CalculationSkippedDetail{
							AccountID: "N/A - System", ProgramID: latestProgramDetailsCalc.ProgramID, Reason: "CYCLE_AMOUNT_CALC_ERROR", Details: calcErrForCycleAmount.Error(),
						})
					} else {
						_, skippedCalcDetails, initialConsideredScheduled, eligibleScheduled, errCalc = appCtx.Calculator.CalculateRewards(latestProgramDetailsCalc, currentCyclePayoutAmountDecimal)
					}
					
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

					payoutExecReport, errPayout := appCtx.PayoutExecutor.ExecutePayouts(appCtx, appCtx.Config, latestProgramDetailsPayout) // Pass appCtx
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
					// Add ProgramRunSummary to AppContext
					appCtx.AddProgramRunSummary(payoutExecReport.ProgramSummary)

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

	// Print consolidated summary of the initial phase (e.g., initialRunPrograms results)
	// before deciding on standby.
	logrus.Info("Imprimiendo resumen consolidado de la fase de inicialización/planificación...")
	ui.PrintConsolidatedSummary(appCtx) // This will show summaries from initialRunPrograms
	appCtx.ClearAccumulatedSummaries()   // Clear them so the next consolidated report is fresh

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
			// Hay tareas, encontrar la próxima ejecución DE UN PROGRAMA DE RECOMPENSAS
			allTasks := appCtx.Scheduler.GetTasks()
			var rewardProgramTasks []scheduler.Task // scheduler.Task, not models.Task
			for _, task := range allTasks {
				// Filter for reward program tasks (typically ending in "_run")
				// and also ensure it's not the daily_token_burn or stellar_sync
				if strings.HasSuffix(task.ID, "_run") && task.ID != "daily_token_burn_run" { // Assuming daily_token_burn might also end in _run if not handled
					// A more robust way might be to check against program IDs from config if available
					// For now, suffix check is a common pattern.
					// Let's refine: check if task.ID (without _run) is a known program ID.
					isRewardProg := false
					taskBaseID := strings.TrimSuffix(task.ID, "_run")
					for _, rp := range appCtx.Config.RewardPrograms {
						if rp.ProgramID == taskBaseID {
							isRewardProg = true
							break
						}
					}
					if isRewardProg {
						rewardProgramTasks = append(rewardProgramTasks, task)
					}
				}
			}

			var earliestNextRun time.Time
			earliestTaskID := "N/A (Ningún programa de recompensa)"
			first := true

			if len(rewardProgramTasks) == 0 {
				logrus.Warn("No hay tareas de programas de recompensa activas programadas. El sistema podría entrar en espera indefinida si no hay otras tareas (como daily_burn).")
				// If no reward programs, standby logic might behave unexpectedly or rely on other tasks like daily_burn.
				// For now, let it proceed; if daily_burn is also far, it will sleep. If no tasks at all, scheduler might stop.
				// This case means scheduledCount > 0 was due to non-reward-program tasks.
			} else {
				for _, task := range rewardProgramTasks {
					if !task.NextRun.IsZero() {
						if first || task.NextRun.Before(earliestNextRun) {
							earliestNextRun = task.NextRun
							earliestTaskID = task.ID
							first = false
						}
					}
				}
			}
			
			// Continuar solo si encontramos una próxima ejecución válida DE UN PROGRAMA DE RECOMPENSAS
			if !first && !earliestNextRun.IsZero() { 
				now := time.Now()
				durationUntilNext := earliestNextRun.Sub(now)
				standbyThreshold := 2 * time.Minute 
				wakeUpMargin := 30 * time.Second    

				logrus.Infof("Próximo ciclo de programa de recompensa ('%s') programado para %s (en %s).", earliestTaskID, earliestNextRun.Format(time.RFC1123), durationUntilNext.Round(time.Second))

				if durationUntilNext > standbyThreshold {
					// Entrar en modo espera (next reward program task > 2 minutes away)
					logrus.Warnf("La próxima tarea está a más de %v. Entrando en modo de espera.", standbyThreshold)
					
					// Print consolidated summary before stopping scheduler and entering standby
					logrus.Info("Imprimiendo resumen consolidado antes de entrar en modo de espera...")
					ui.PrintConsolidatedSummary(appCtx)
					appCtx.ClearAccumulatedSummaries() // Clear summaries after printing

					fmt.Printf("\n%s%s*** SISTEMA ENTRANDO EN MODO DE ESPERA INTELIGENTE ***%s\n", ColorBold, ColorYellow, ColorReset)
					fmt.Printf("%s    Próxima tarea '%s' (%s) en: %s.%s\n", ColorYellow, earliestTaskID, earliestNextRun.Format(time.RFC1123), durationUntilNext.Round(time.Second), ColorReset)
					fmt.Printf("%s    El planificador se detendrá. Reactivación programada %v antes.%s\n", ColorYellow, wakeUpMargin, ColorReset)

					appCtx.Scheduler.Stop() // Detener cron

					wakeUpDelay := durationUntilNext - wakeUpMargin
					if wakeUpDelay < 0 {
						wakeUpDelay = 0 // No puede ser negativo
					}

					logrus.Infof("Programando reactivación del planificador en %v.", wakeUpDelay)

					appCtx.StandbyMutex.Lock()
					appCtx.StandbyWakeupTimer = time.AfterFunc(wakeUpDelay, func() {
						fmt.Printf("\n%s%s*** SISTEMA REACTIVÁNDOSE DESDE MODO DE ESPERA ***%s\n", ColorBold, ColorGreen, ColorReset)
						logrus.Warn("Temporizador de reactivación disparado. Iniciando planificador para los siguientes ciclos...")
						appCtx.Scheduler.Start()
						logrus.Info("Planificador reactivado desde el modo de espera. El sistema está activo para los siguientes ciclos.")
						fmt.Printf("%s    El sistema se ha reactivado y está listo para los siguientes ciclos de recompensas.%s\n\n", ColorGreen, ColorReset)
						// Limpiar el temporizador después de disparar
						appCtx.StandbyMutex.Lock()
						appCtx.StandbyWakeupTimer = nil
						appCtx.StandbyMutex.Unlock()
					})
					appCtx.StandbyMutex.Unlock()

				} else {
					// La próxima tarea está cerca (<= 2 minutes away), el sistema permanece activo.
					logrus.Infof("La próxima tarea ('%s') está dentro de %v. El sistema permanecerá activo y esperando.", earliestTaskID, standbyThreshold)
					
					countdownMutex.Lock()
					if stopCountdownChan != nil { // Stop previous countdown if any
						close(stopCountdownChan)
						stopCountdownChan = nil // Allow new countdown to start
					}
					stopCountdownChan = make(chan struct{})
					go displayCountdown(earliestNextRun, stopCountdownChan)
					countdownMutex.Unlock()
					
					// The fmt.Printf messages for "SISTEMA ACTIVO" are now handled by the countdown or its absence.
					// We can remove the static Printf here if the countdown is sufficient.
					// For now, let's keep a log, the countdown will provide the live update.
					// Log message already includes task ID and time.
					// fmt.Printf("\n%s%s*** SISTEMA ACTIVO - ESPERANDO PRÓXIMO CICLO ***%s\n", ColorBold, ColorCyan, ColorReset)
					// fmt.Printf("%s    Próxima tarea (%s) en: %s.%s\n", ColorCyan, earliestNextRun.Format(time.RFC1123), durationUntilNext.Round(time.Second), ColorReset)


					// Start es idempotente en robfig/cron v3, llamarlo asegura que esté corriendo
					appCtx.Scheduler.Start() 
				}
			} else {
				// No se encontró próxima ejecución (raro si scheduledCount > 0, pero posible si todas las tareas son muy lejanas y el cron no da una 'next' válida o algo así)
				logrus.Warn("Se programaron tareas, pero no se pudo determinar la próxima hora de ejecución. Asegurando que el planificador esté activo como fallback.")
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
			var currentCyclePayoutAmountInitial decimal.Decimal
			var calcErrForCycleAmountInitial error
			var numPayoutsTodayInitial int // Declarar numPayoutsTodayInitial aquí
			var errFreqInitial error       // Declarar errFreqInitial aquí
			
			// --- Dynamic Payout Amount Calculation for Initial Run (moved outside anonymous funcs) ---
			progForInitialRun := program // Use a copy for calculations
			totalDailyRewardDecimalInitial, err := decimal.NewFromString(appCtx.Config.TotalDailyRewardAmount)
			if err != nil {
				logrus.WithError(err).Error("[INITIAL RUN] Error parsing TotalDailyRewardAmount from config for " + progForInitialRun.ProgramID)
				currentCyclePayoutAmountInitial = decimal.Zero
				calcErrForCycleAmountInitial = fmt.Errorf("invalid TotalDailyRewardAmount: %w", err)
			}

			if calcErrForCycleAmountInitial == nil {
				var groupPercentageDecimalInitial decimal.Decimal
				var groupTypeInitial string

				if progForInitialRun.Type == "liquidity_pool" {
					groupTypeInitial = "LP"
					groupPercentageDecimalInitial, err = utils.ParsePercentage(appCtx.Config.GroupAllocations.LPPercentage)
				} else if progForInitialRun.Type == "holding" {
					groupTypeInitial = "Holder"
					groupPercentageDecimalInitial, err = utils.ParsePercentage(appCtx.Config.GroupAllocations.HolderPercentage)
				} else {
					err = fmt.Errorf("unknown program type: %s", progForInitialRun.Type)
				}

				if err != nil {
					logrus.WithError(err).WithField("program_id", progForInitialRun.ProgramID).Error("[INITIAL RUN] Error parsing group allocation percentage")
					currentCyclePayoutAmountInitial = decimal.Zero
					calcErrForCycleAmountInitial = fmt.Errorf("invalid group allocation for program %s: %w", progForInitialRun.ProgramID, err)
				}

				if calcErrForCycleAmountInitial == nil {
					dailyAmountForGroupInitial := totalDailyRewardDecimalInitial.Mul(groupPercentageDecimalInitial)
					
					totalWeightInGroupInitial := decimal.Zero
					for _, progCfg := range appCtx.Config.RewardPrograms {
						if progCfg.IsActive && progCfg.Type == progForInitialRun.Type {
							weight := decimal.NewFromFloat(progCfg.ProgramWeight)
							if weight.LessThanOrEqual(decimal.Zero) {
								weight = decimal.NewFromInt(1)
							}
							totalWeightInGroupInitial = totalWeightInGroupInitial.Add(weight)
						}
					}

					if totalWeightInGroupInitial.IsZero() {
						logrus.WithField("group", groupTypeInitial).Error("[INITIAL RUN] Total weight for group is zero, cannot allocate program share for " + progForInitialRun.ProgramID)
						currentCyclePayoutAmountInitial = decimal.Zero
						calcErrForCycleAmountInitial = fmt.Errorf("total weight for group %s is zero", groupTypeInitial)
					} else {
						programWeightDecimalInitial := decimal.NewFromFloat(progForInitialRun.ProgramWeight)
						if programWeightDecimalInitial.LessThanOrEqual(decimal.Zero) {
							programWeightDecimalInitial = decimal.NewFromInt(1)
						}
						programDailyShareDecimalInitial := programWeightDecimalInitial.Div(totalWeightInGroupInitial).Mul(dailyAmountForGroupInitial)

						numPayoutsTodayInitial, errFreqInitial = utils.CalculatePayoutsPerDay(progForInitialRun.PayoutFrequency) // Usar = en lugar de :=
						if errFreqInitial != nil {
							logrus.WithError(errFreqInitial).WithField("program_id", progForInitialRun.ProgramID).Error("[INITIAL RUN] Error calculating payouts per day from frequency")
							currentCyclePayoutAmountInitial = decimal.Zero
							calcErrForCycleAmountInitial = fmt.Errorf("invalid frequency for program %s: %w", progForInitialRun.ProgramID, errFreqInitial)
							numPayoutsTodayInitial = -1 // Indicar error o valor no calculado
						} else if numPayoutsTodayInitial == 0 {
							logrus.WithField("program_id", progForInitialRun.ProgramID).Error("[INITIAL RUN] Calculated payouts per day is zero, cannot determine cycle amount.")
							currentCyclePayoutAmountInitial = decimal.Zero
							calcErrForCycleAmountInitial = fmt.Errorf("payouts per day is zero for program %s", progForInitialRun.ProgramID)
							// numPayoutsTodayInitial ya es 0 en este caso
						} else {
							currentCyclePayoutAmountInitial = programDailyShareDecimalInitial.Div(decimal.NewFromInt(int64(numPayoutsTodayInitial)))
						}
					}
				}
			}
			logrus.WithFields(logrus.Fields{
				"program_id":                      progForInitialRun.ProgramID,
				"payout_frequency_used":           progForInitialRun.PayoutFrequency,
				"calculated_payouts_per_day":      numPayoutsTodayInitial,
				"total_daily_reward_config":       appCtx.Config.TotalDailyRewardAmount,
				"group_lp_percentage_config":      appCtx.Config.GroupAllocations.LPPercentage,
				"group_holder_percentage_config":  appCtx.Config.GroupAllocations.HolderPercentage,
				"program_weight_config":           progForInitialRun.ProgramWeight,
				// "calculated_daily_amount_for_group": dailyAmountForGroupInitial.String(), // Necesitaría dailyAmountForGroupInitial aquí
				// "calculated_program_daily_share":  programDailyShareDecimalInitial.String(), // Necesitaría programDailyShareDecimalInitial aquí
				"calculated_cycle_payout_amount":  currentCyclePayoutAmountInitial.String(),
				"error_in_cycle_amount_calc":      calcErrForCycleAmountInitial, // Será nil si no hay error
			}).Info("DEBUG: Dynamic Payout Amount Calculation Details (Initial Run)")
			// --- End Dynamic Payout Amount Calculation for Initial Run ---
			
			// Calculation anonymous function
			func(prog models.RewardProgram, cycleAmount decimal.Decimal, cycleAmountErr error) {
				appCtx.ExecutionLock.Lock()
				defer appCtx.ExecutionLock.Unlock()
				logrus.Infof("[INITIAL RUN] LOCK ACQUIRED for calculation: %s", prog.ProgramID)
				logrus.Infof("[INITIAL RUN] Ejecutando cálculo de recompensas para: %s (%s)", prog.ProjectName, prog.ProgramID)
				var errCalcLoop error // Use a different error variable name to avoid conflict

				if cycleAmountErr != nil {
					logrus.WithError(cycleAmountErr).WithField("program_id", prog.ProgramID).Error("[INITIAL RUN] Skipping reward calculation due to error in determining cycle payout amount.")
					// Use append for skippedCalcDetailsInitial as it's a slice
					skippedCalcDetailsInitial = append(skippedCalcDetailsInitial, models.CalculationSkippedDetail{
						AccountID: "N/A - System", ProgramID: prog.ProgramID, Reason: "CYCLE_AMOUNT_CALC_ERROR", Details: cycleAmountErr.Error(),
					})
				} else {
					// Assign to outer scope variables
					_, skippedCalcDetailsInitial, initialConsideredCountInitial, eligibleCountInitial, errCalcLoop = appCtx.Calculator.CalculateRewards(prog, cycleAmount)
				}

				if errCalcLoop != nil {
					logrus.WithFields(logrus.Fields{"program_id": prog.ProgramID, "project": prog.ProjectName, "error": errCalcLoop}).Error("[INITIAL RUN] Error durante el cálculo de recompensas")
				} else {
					logrus.Infof("[INITIAL RUN] Cálculo de recompensas completado para: %s (%s)", prog.ProjectName, prog.ProgramID)
				}
				logrus.Infof("[INITIAL RUN] LOCK RELEASED for calculation: %s", prog.ProgramID)
			}(program, currentCyclePayoutAmountInitial, calcErrForCycleAmountInitial) // Pass calculated values

			// Payout anonymous function
			func(prog models.RewardProgram) { // This function does not need cycleAmount or cycleAmountErr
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
				// Add minimal summary to appCtx as well
				appCtx.AddProgramRunSummary(minimalReportInitial.ProgramSummary)
				return
			}

			payoutExecReportInitial, err := appCtx.PayoutExecutor.ExecutePayouts(appCtx, appCtx.Config, prog) // Pass appCtx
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
			// Add ProgramRunSummary to AppContext
			appCtx.AddProgramRunSummary(payoutExecReportInitial.ProgramSummary)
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
