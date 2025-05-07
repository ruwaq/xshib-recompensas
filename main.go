// main.go - Punto de entrada del sistema de recompensas Stellar
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/munay/xshib-rewards-system/config"
	"github.com/munay/xshib-rewards-system/env"
	"github.com/munay/xshib-rewards-system/models"
	"github.com/munay/xshib-rewards-system/rewards"
	"github.com/munay/xshib-rewards-system/scheduler"
	"github.com/munay/xshib-rewards-system/stellar"
	"github.com/sirupsen/logrus"
)

// AppContext holds shared application resources.
type AppContext struct {
	Reader         *bufio.Reader
	Config         *config.Config // Pointer to the current, potentially reloaded, config
	Calculator     *rewards.Calculator
	PayoutExecutor *rewards.PayoutExecutor
	Scheduler      *scheduler.Scheduler
	PayoutsCache   *models.PayoutsCache
	LogFile        *os.File // To access the log file path for viewing
}

// Global instance of AppContext to allow pollConfigAndRescheduleIfNeeded to update its Config field.
// This is a simplification. A more advanced setup might use channels or callbacks.
var globalAppCtx *AppContext

func main() {
	// Configurar logging
	logFile := setupLogging() // setupLogging now returns the logFile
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
	logInitialConfigDebug(cfg)

	stellar.InitHorizonClient(cfg.HorizonURL, cfg.Network)
	horizonClientGetter := stellar.GetHorizonClient
	payoutsCacheInstance := models.NewPayoutsCache()
	calculatorInstance := rewards.NewCalculator(cfg, horizonClientGetter, payoutsCacheInstance)
	payoutExecutorInstance := rewards.NewPayoutExecutor(cfg, horizonClientGetter, payoutsCacheInstance)
	schedulerInstance := scheduler.NewScheduler()

	// Initialize globalAppCtx
	globalAppCtx = &AppContext{
		Reader:         bufio.NewReader(os.Stdin),
		Config:         cfg, // Initial config
		Calculator:     calculatorInstance,
		PayoutExecutor: payoutExecutorInstance,
		Scheduler:      schedulerInstance,
		PayoutsCache:   payoutsCacheInstance,
		LogFile:        logFile,
	}

	globalAppCtx.Scheduler.Start()
	logrus.Info("Planificador de tareas iniciado")

	scheduleTasks(globalAppCtx) // Pass AppContext to scheduleTasks

	runCLI(globalAppCtx)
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

func runCLI(appCtx *AppContext) {
	for {
		fmt.Println("\n╭─────────────────────────────────────────╮")
		fmt.Println("│     SISTEMA DE RECOMPENSAS STELLAR     │")
		fmt.Println("╰─────────────────────────────────────────╯")
		fmt.Printf("\n• Red: \033[36m%s\033[0m | Horizon: %s", appCtx.Config.Network, appCtx.Config.HorizonURL)
		fmt.Printf("\n• Programas activos: \033[32m%d\033[0m | Hora: %s\n",
			countActivePrograms(appCtx.Config.RewardPrograms),
			time.Now().Format("2006-01-02 15:04:05"))

		fmt.Println("\n[ MONITOREO ]")
		fmt.Println("   1. Estado de programas")
		fmt.Println("   2. Transacciones recientes (Vista rápida)")
		fmt.Println("   3. Estado de tareas programadas")
		fmt.Println("   4. Ver transacciones (Vista detallada)")
		fmt.Println("\n[ CONTROL Y EJECUCIÓN ]")
		fmt.Println("   5. Ejecutar cálculo de recompensas (Manual)")
		fmt.Println("   6. Ejecutar pagos de recompensas (Manual)")
		fmt.Println("\n[ GESTIÓN DE PROGRAMAS ]")
		fmt.Println("   7. Iniciar todos los programas activos")
		fmt.Println("   8. Pausar todos los programas activos")
		fmt.Println("\n[ SISTEMA ]")
		fmt.Println("   9. Ver logs del sistema (Archivo)")
		fmt.Println("   0. Salir")
		fmt.Print("\nSelecciona una opción: ")

		input, err := appCtx.Reader.ReadString('\n')
		if err != nil {
			fmt.Println("Error reading input:", err)
			continue
		}
		input = strings.TrimSpace(input)

		switch input {
		case "1":
			handleShowProgramStatus(appCtx)
		case "2":
			handleShowRecentTransactionsQuick(appCtx)
		case "3":
			handleShowScheduledTasks(appCtx)
		case "4":
			handleShowRecentTransactionsDetailed(appCtx)
		case "5":
			handleManualCalculateRewards(appCtx)
		case "6":
			handleManualExecutePayouts(appCtx)
		case "7":
			handleStartAllPrograms(appCtx)
		case "8":
			handlePauseAllPrograms(appCtx)
		case "9":
			handleViewSystemLogs(appCtx)
		case "0":
			fmt.Print("\033[H\033[2J")
			fmt.Println("\n╭─────────────────────────────────────────╮")
			fmt.Println("│      \033[34mSALIENDO DEL SISTEMA...\033[0m       │")
			fmt.Println("╰─────────────────────────────────────────╯")
			fmt.Println("\n\033[32m✓ Sistema de recompensas Stellar finalizado correctamente\033[0m")
			fmt.Println("\n¡Hasta pronto!")
			return
		default:
			fmt.Print("\033[H\033[2J")
			fmt.Println("\n\033[31m✖ Opción inválida\033[0m")
			fmt.Println("\nPor favor, selecciona una opción válida del menú.")
		}
	}
}

// --- Handler Functions ---

func handleShowProgramStatus(appCtx *AppContext) {
	fmt.Print("\033[H\033[2J")
	fmt.Println("\n╭─────────────────────────────────────────╮")
	fmt.Println("│       ESTADO DE PROGRAMAS ACTIVOS      │")
	fmt.Println("╰─────────────────────────────────────────╯")
	fmt.Printf("Actualizado: \033[36m%s\033[0m\n\n", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Println("┌────┬──────────────────┬─────────┬──────────┬────────────────────┐")
	fmt.Println("│ ID │ PROGRAMA        │ ESTADO  │ ASSET    │ PRÓXIMO PAGO      │")
	fmt.Println("├────┼──────────────────┼─────────┼──────────┼────────────────────┤")
	for i, prog := range appCtx.Config.RewardPrograms {
		status := "\033[31m✖\033[0m"
		if prog.IsActive && (isLiquidityProgramEnabled(prog.LiquidityProgram) || isHoldingProgramEnabled(prog.HoldingProgram)) {
			status = "\033[32m✓\033[0m"
		}
		nombre := prog.ProjectName
		if len(nombre) > 16 {
			nombre = nombre[:13] + "..."
		}
		allTasks := appCtx.Scheduler.GetTasks()
		proxPago := "N/A"
		payoutTaskID := prog.ProgramID + "_payout"
		for _, task := range allTasks {
			if task.ID == payoutTaskID {
				if !task.NextRun.IsZero() {
					proxPago = task.NextRun.Format("02/01/06 15:04:05")
				} else {
					proxPago = "No programado"
				}
				break
			}
		}
		fmt.Printf("│ %2d │ %-16s │ %-7s │ %-8s │ %-18s │\n", i+1, nombre, status, prog.RewardAsset.Code, proxPago)
	}
	fmt.Println("└────┴──────────────────┴─────────┴──────────┴────────────────────┘")
	fmt.Println("\n• Información de configuración:")
	for _, prog := range appCtx.Config.RewardPrograms {
		fmt.Printf("  - %s:\n    ID: %s\n    Distribución: %s\n    Frecuencias: %s / %s\n",
			prog.ProjectName,
			prog.ProgramID,
			prog.DistributionAccountPublicKey[:8]+"...",
			prog.CalculationFrequency,
			prog.PayoutFrequency)
		// Add Liquidity Pool link if applicable
		if prog.Type == "liquidity_pool" && prog.LiquidityProgram.PoolID != "" {
			poolLink := getStellarExpertLiquidityPoolLink(prog.LiquidityProgram.PoolID, appCtx.Config.Network)
			fmt.Printf("    Pool Link: %s\n", poolLink)
		}
	}
	waitForEnter(appCtx.Reader)
}

func handleShowRecentTransactionsQuick(appCtx *AppContext) {
	fmt.Print("\033[H\033[2J")
	fmt.Println("\n╭─────────────────────────────────────────╮")
	fmt.Println("│        TRANSACCIONES RECIENTES         │")
	fmt.Println("╰─────────────────────────────────────────╯")
	txs, err := stellar.GetRecentTransactions(appCtx.Config.Network)
	if err != nil {
		fmt.Printf("\033[31m✖ Error al obtener transacciones: %v\033[0m\n", err)
	} else {
		fmt.Printf("Red: \033[36m%s\033[0m | Actualizado: %s\n\n", strings.ToUpper(appCtx.Config.Network), time.Now().Format("2006-01-02 15:04:05"))
		if len(txs) == 0 {
			fmt.Println("\033[33m⚠ No se encontraron transacciones recientes\033[0m")
		} else {
			fmt.Println("┌────┬─────────────────┬──────────┬─────────────────┬────────────────┐")
			fmt.Println("│ ID │ FECHA/HORA     │ ESTADO   │ MEMO            │ HASH           │")
			fmt.Println("├────┼─────────────────┼──────────┼─────────────────┼────────────────┤")
			for i, tx := range txs {
				estadoColor := "\033[32m✓\033[0m"
				estadoTexto := "EXITOSA"
				if !tx.Successful {
					estadoColor = "\033[31m✖\033[0m"
					estadoTexto = "FALLIDA"
				}
				memo := tx.Memo
				if len(memo) > 15 {
					memo = memo[:12] + "..."
				}
				fmt.Printf("│ %2d │ %s │ %s %-7s │ %-15s │ %s... │\n", i+1, tx.LedgerCloseTime.Format("2006-01-02 15:04"), estadoColor, estadoTexto, memo, tx.Hash[:8])
			}
			fmt.Println("└────┴─────────────────┴──────────┴─────────────────┴────────────────┘")
			fmt.Println("\n• Enlaces a transacciones:")
			for i, tx := range txs {
				if i >= 3 { break } // Show only first 3 links for quick view
				fmt.Printf("  %d. %s\n", i+1, getStellarExplorerLink(tx.Hash, appCtx.Config.Network))
			}
		}
	}
	waitForEnter(appCtx.Reader)
}

func handleShowScheduledTasks(appCtx *AppContext) {
	fmt.Print("\033[H\033[2J")
	fmt.Println("\n=== Estado de Tareas Programadas (Tiempo Real) ===")
	fmt.Printf("Hora actual: %s\n\n", time.Now().Format("2006-01-02 15:04:05"))
	tasks := appCtx.Scheduler.GetTasks()
	if len(tasks) == 0 {
		fmt.Println("No hay tareas programadas actualmente.")
	} else {
		fmt.Println("ID | TIPO       | PROGRAMA          | PRÓXIMA EJECUCIÓN      | TIEMPO RESTANTE")
		fmt.Println("---------------------------------------------------------------------------------")
		now := time.Now()
		for i, task := range tasks {
			taskType := "Cálculo"
			if strings.HasSuffix(task.ID, "_payout") {
				taskType = "Pago"
			} else if task.ID == "config_poll" {
				taskType = "Config"
			}
			programID := strings.TrimSuffix(strings.TrimSuffix(task.ID, "_calc"), "_payout")
			timeRemaining := task.NextRun.Sub(now)
			timeRemainingStr := fmt.Sprintf("%02d:%02d:%02d", int(timeRemaining.Hours()), int(timeRemaining.Minutes())%60, int(timeRemaining.Seconds())%60)
			colorCode := "\033[32m"
			if timeRemaining < 5*time.Minute {
				colorCode = "\033[31m"
			} else if timeRemaining < 30*time.Minute {
				colorCode = "\033[33m"
			}
			fmt.Printf("%2d | %-10s | %-17s | %s | %s%s\033[0m\n", i+1, taskType, programID, task.NextRun.Format("2006-01-02 15:04:05"), colorCode, timeRemainingStr)
		}
	}
	waitForEnter(appCtx.Reader)
}

func handleShowRecentTransactionsDetailed(appCtx *AppContext) {
	fmt.Print("\033[H\033[2J")
	fmt.Println("\n\033[36m⟳ Obteniendo transacciones recientes en tiempo real...\033[0m")
	txs, err := stellar.GetRecentTransactions(appCtx.Config.Network)
	if err != nil {
		fmt.Printf("\033[31m✖ Error al obtener transacciones: %v\033[0m\n", err)
	} else {
		fmt.Print("\033[H\033[2J")
		fmt.Printf("\n\033[34m=== Últimas Transacciones de la Red %s ===\033[0m\n", strings.ToUpper(appCtx.Config.Network))
		fmt.Printf("Hora actual: \033[36m%s\033[0m | Actualizado en tiempo real\n\n", time.Now().Format("2006-01-02 15:04:05"))
		if len(txs) == 0 {
			fmt.Println("\033[33m⚠ No se encontraron transacciones recientes\033[0m")
		} else {
			fmt.Println("ID | FECHA/HORA       | ESTADO    | MEMO                | ENLACE")
			fmt.Println("-------------------------------------------------------------------")
			for i, tx := range txs {
				estadoColor := "\033[32m"
				estado := "EXITOSA"
				if !tx.Successful {
					estadoColor = "\033[31m"
					estado = "FALLIDA"
				}
				memo := tx.Memo
				if len(memo) > 15 {
					memo = memo[:12] + "..."
				}
				enlace := getStellarExplorerLink(tx.Hash, appCtx.Config.Network)
				fmt.Printf("%2d | %s | %s%-9s\033[0m | %-19s | \033[36m%s\033[0m\n", i+1, tx.LedgerCloseTime.Format("2006-01-02 15:04"), estadoColor, estado, memo, enlace)
			}
		}
	}
	waitForEnter(appCtx.Reader)
}

func handleManualCalculateRewards(appCtx *AppContext) {
	fmt.Print("\033[H\033[2J")
	fmt.Println("\n╭─────────────────────────────────────────╮")
	fmt.Println("│       CÁLCULO MANUAL DE RECOMPENSAS    │")
	fmt.Println("╰─────────────────────────────────────────╯")
	selectedProgram, err := selectTrulyActiveProgram(appCtx.Config.RewardPrograms, appCtx.Reader, "calcular recompensas")
	if err != nil {
		waitForEnter(appCtx.Reader)
		return
	}
	if selectedProgram == nil {
		waitForEnter(appCtx.Reader)
		return
	}
	logrus.Infof("Iniciando cálculo manual de recompensas para el programa: %s (%s), Asset: %s, Cuenta de Distribución: %s...", selectedProgram.ProjectName, selectedProgram.ProgramID, selectedProgram.RewardAsset.Code, selectedProgram.DistributionAccountPublicKey[:12])
	fmt.Printf("\n\033[36m⟳ Calculando recompensas para %s (Asset: %s) desde cuenta %s...\033[0m\n", selectedProgram.ProjectName, selectedProgram.RewardAsset.Code, selectedProgram.DistributionAccountPublicKey[:12])
	fmt.Println("\033[36m   └── Por favor, espera mientras se completa el proceso...\033[0m")
	err = appCtx.Calculator.CalculateRewards(*selectedProgram)
	if err != nil {
		logrus.WithError(err).Errorf("Error al calcular recompensas manualmente para %s", selectedProgram.ProgramID)
		fmt.Printf("\n\033[31m✖ Error durante el cálculo de recompensas para %s: %v\033[0m\n", selectedProgram.ProjectName, err)
		fmt.Println("\033[33m⚠ Revisar logs para detalles completos del error.\033[0m")
	} else {
		fmt.Println("\033[32m✓ Cálculo de recompensas completado exitosamente.\033[0m")
	}
	waitForEnter(appCtx.Reader)
}

func handleManualExecutePayouts(appCtx *AppContext) {
	fmt.Print("\033[H\033[2J")
	fmt.Println("\n╭─────────────────────────────────────────╮")
	fmt.Println("│        EJECUCIÓN MANUAL DE PAGOS       │")
	fmt.Println("╰─────────────────────────────────────────╯")
	selectedProgram, err := selectTrulyActiveProgram(appCtx.Config.RewardPrograms, appCtx.Reader, "ejecutar pagos")
	if err != nil {
		waitForEnter(appCtx.Reader)
		return
	}
	if selectedProgram == nil {
		waitForEnter(appCtx.Reader)
		return
	}
	logrus.Infof("Iniciando ejecución manual de pagos para el programa: %s (%s), Asset: %s, Cuenta de Distribución: %s...", selectedProgram.ProjectName, selectedProgram.ProgramID, selectedProgram.RewardAsset.Code, selectedProgram.DistributionAccountPublicKey[:12])
	fmt.Printf("\n\033[36m⟳ Ejecutando pagos para %s desde cuenta %s...\033[0m\n", selectedProgram.ProjectName, selectedProgram.DistributionAccountPublicKey[:12])
	fmt.Println("\033[36m   └── Por favor, espera mientras se completa el proceso...\033[0m")

	appCtx.PayoutExecutor.ClearLastTransactionHashes() // Clear previous hashes for this manual run
	
	// Check for pending rewards *before* attempting payouts
	pendingRewards := appCtx.PayoutsCache.GetRewards(selectedProgram.ProgramID)
	unpaidRewardsExist := false
	for _, r := range pendingRewards {
		if !r.Paid {
			unpaidRewardsExist = true
			break
		}
	}

	if !unpaidRewardsExist {
		fmt.Println("\n\033[33mℹ No hay recompensas pendientes de pago para este programa.\033[0m")
		waitForEnter(appCtx.Reader)
		return
	}

	// ExecutePayouts itself logs errors for individual payments.
	// It returns nil unless there's an issue fetching rewards initially (already checked by implication).
	executionErr := appCtx.PayoutExecutor.ExecutePayouts(*selectedProgram) 
	txHashes := appCtx.PayoutExecutor.GetLastTransactionHashes()

	if executionErr != nil {
		// This error is less likely now given the pre-check, but handle defensively.
		logrus.WithError(executionErr).Errorf("Error general durante la configuración de la ejecución de pagos para %s", selectedProgram.ProgramID)
		fmt.Printf("\n\033[31m✖ Error al iniciar el proceso de pagos: %v\033[0m\n", executionErr)
	}

	if len(txHashes) > 0 {
		fmt.Println("\n\033[32m✓ Transacciones de pago exitosas enviadas:\033[0m")
		for i, txHash := range txHashes {
			fmt.Printf("  %d. Hash: %s (Link: %s)\n", i+1, txHash, getStellarExplorerLink(txHash, appCtx.Config.Network))
		}
	} else {
		// If txHashes is empty, it means no transactions were *successfully* submitted.
		// We already checked if unpaidRewardsExist.
		fmt.Println("\n\033[31m✖ No se completó exitosamente ninguna transacción de pago.\033[0m")
		fmt.Println("\033[33m   Revisar logs para detalles de errores individuales en los intentos de pago.\033[0m")
	}
	
	// General completion message, success or partial success indicated by hashes.
	fmt.Println("\nProceso de ejecución de pagos manuales finalizado.")
	waitForEnter(appCtx.Reader)
}

func handleStartAllPrograms(appCtx *AppContext) {
	fmt.Print("\033[H\033[2J")
	fmt.Println("\n╭─────────────────────────────────────────╮")
	fmt.Println("│    \033[34mINICIAR TODOS LOS PROGRAMAS\033[0m   │")
	fmt.Println("╰─────────────────────────────────────────╯")
	fmt.Println("\n\033[36m⟳ Iniciando todos los programas de recompensas...\033[0m")
	programCount := 0
	for _, prog := range appCtx.Config.RewardPrograms {
		if prog.IsActive {
			if isLiquidityProgramEnabled(prog.LiquidityProgram) || isHoldingProgramEnabled(prog.HoldingProgram) {
				appCtx.Scheduler.ResumeTask(prog.ProgramID + "_calc")
				appCtx.Scheduler.ResumeTask(prog.ProgramID + "_payout")
				programCount++
				fmt.Printf("  • %s: \033[32mIniciado\033[0m\n", prog.ProjectName)
			}
		}
	}
	if programCount > 0 {
		fmt.Printf("\n\033[32m✓ %d programas iniciados exitosamente\033[0m\n", programCount)
	} else {
		fmt.Println("\n\033[33m⚠ No hay programas activos para iniciar\033[0m")
	}
	waitForEnter(appCtx.Reader)
}

func handlePauseAllPrograms(appCtx *AppContext) {
	fmt.Print("\033[H\033[2J")
	fmt.Println("\n╭─────────────────────────────────────────╮")
	fmt.Println("│     \033[34mPAUSAR TODOS LOS PROGRAMAS\033[0m     │")
	fmt.Println("╰─────────────────────────────────────────╯")
	fmt.Println("\n\033[36m⟳ Pausando todos los programas de recompensas...\033[0m")
	programCount := 0
	for _, prog := range appCtx.Config.RewardPrograms {
		if prog.IsActive { // Only attempt to pause tasks for programs marked as active in config
			// We pause tasks regardless of sub-program status, as they might be active due to config
			appCtx.Scheduler.PauseTask(prog.ProgramID + "_calc")
			appCtx.Scheduler.PauseTask(prog.ProgramID + "_payout")
			programCount++
			fmt.Printf("  • %s: \033[33mPausado\033[0m\n", prog.ProjectName)
		}
	}
	if programCount > 0 {
		fmt.Printf("\n\033[32m✓ %d conjuntos de tareas de programas pausados exitosamente\033[0m\n", programCount)
	} else {
		fmt.Println("\n\033[33m⚠ No hay programas activos para pausar\033[0m")
	}
	waitForEnter(appCtx.Reader)
}

func handleViewSystemLogs(appCtx *AppContext) {
	fmt.Print("\033[H\033[2J")
	fmt.Println("\n╭─────────────────────────────────────────╮")
	fmt.Println("│      \033[34mLOGS DEL SISTEMA\033[0m        │")
	fmt.Println("╰─────────────────────────────────────────╯")
	fmt.Println("\n\033[36m⟳ Cargando logs del sistema...\033[0m")
	if appCtx.LogFile == nil {
		fmt.Println("\033[31m✖ Archivo de log no inicializado.\033[0m")
	} else {
		logFilePath := appCtx.LogFile.Name()
		file, err := os.Open(logFilePath)
		if err != nil {
			fmt.Printf("\033[31m✖ Error al abrir archivo de log (%s): %v\033[0m\n", logFilePath, err)
		} else {
			defer file.Close()
			scanner := bufio.NewScanner(file)
			var lines []string
			for scanner.Scan() {
				lines = append(lines, scanner.Text())
			}
			if err := scanner.Err(); err != nil {
				fmt.Printf("\033[31m✖ Error al leer archivo de log: %v\033[0m\n", err)
			}
			fmt.Printf("\nMostrando últimas líneas de: \033[36m%s\033[0m\n\n", logFilePath)
			start := 0
			if len(lines) > 50 {
				start = len(lines) - 50
			}
			for i := start; i < len(lines); i++ {
				fmt.Println(lines[i])
			}
			if len(lines) == 0 {
				fmt.Println("\033[33mEl archivo de log está vacío.\033[0m")
			}
		}
	}
	waitForEnter(appCtx.Reader)
}

// --- Helper & Setup Functions ---

func selectTrulyActiveProgram(programs []models.RewardProgram, reader *bufio.Reader, actionVerb string) (*models.RewardProgram, error) {
	var trulyActivePrograms []models.RewardProgram
	for _, prog := range programs {
		if prog.IsActive && (isLiquidityProgramEnabled(prog.LiquidityProgram) || isHoldingProgramEnabled(prog.HoldingProgram)) {
			trulyActivePrograms = append(trulyActivePrograms, prog)
		}
	}
	if len(trulyActivePrograms) == 0 {
		fmt.Println("\n\033[33m⚠ No hay programas verdaderamente activos disponibles para esta acción.\033[0m")
		return nil, nil
	}
	fmt.Printf("\nSelecciona el programa para %s:\n", actionVerb)
	for i, prog := range trulyActivePrograms {
		fmt.Printf("  %d. %s (Asset: %s)\n", i+1, prog.ProjectName, prog.RewardAsset.Code)
	}
	fmt.Println("  0. Cancelar")
	fmt.Print("\nIngresa el número del programa: ")
	input, err := reader.ReadString('\n')
	if err != nil {
		logrus.WithError(err).Error("Error leyendo la entrada del usuario")
		fmt.Println("\n\033[31m✖ Error al leer la entrada.\033[0m")
		return nil, err
	}
	input = strings.TrimSpace(input)
	programChoice, err := strconv.Atoi(input)
	if err != nil {
		fmt.Println("\n\033[31m✖ Entrada inválida. Debes ingresar un número.\033[0m")
		return nil, fmt.Errorf("entrada inválida: %w", err)
	}
	if programChoice == 0 {
		fmt.Println("\nOperación cancelada.")
		return nil, nil
	}
	if programChoice < 1 || programChoice > len(trulyActivePrograms) {
		fmt.Println("\n\033[31m✖ Número de programa fuera de rango.\033[0m")
		return nil, errors.New("número de programa fuera de rango")
	}
	return &trulyActivePrograms[programChoice-1], nil
}

func waitForEnter(reader *bufio.Reader) {
	fmt.Println("\nPresiona Enter para volver al menú principal...")
	_, _ = reader.ReadString('\n')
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

func cleanup(logFileToClose *os.File, appCtx *AppContext) {
	if appCtx != nil && appCtx.Scheduler != nil {
		appCtx.Scheduler.Stop()
		logrus.Info("Planificador de tareas detenido")
	}
	if logFileToClose != nil {
		logFileToClose.Close()
		// Logrus might still try to write to os.Stdout if it was part of MultiWriter
		// For simplicity, we don't reconfigure logrus output here before exit.
		fmt.Println("INFO: Archivo de log cerrado.") // Use fmt as logrus might be closed
	}
}

func setupSignalHandler(logFileToClose *os.File, appCtx *AppContext) {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigChan
		logrus.Infof("Señal %v recibida, iniciando apagado graceful...", sig)
		cleanup(logFileToClose, appCtx)
		os.Exit(0)
	}()
}

func getStellarExplorerLink(txHash string, network string) string {
	// network should be "public" or "testnet"
	if network != "public" && network != "testnet" {
		logrus.Warnf("getStellarExplorerLink llamado con red inválida: %s. Usando 'public' por defecto.", network)
		network = "public" // Default to public if invalid network provided
	}
	return fmt.Sprintf("https://stellar.expert/explorer/%s/tx/%s", network, txHash)
}

// getStellarExpertLiquidityPoolLink genera el enlace al explorador de Stellar para un pool de liquidez
func getStellarExpertLiquidityPoolLink(poolID string, network string) string {
	// network should be "public" or "testnet"
	if network != "public" && network != "testnet" {
		logrus.Warnf("getStellarExpertLiquidityPoolLink llamado con red inválida: %s. Usando 'public' por defecto.", network)
		network = "public" // Default to public if invalid network provided
	}
	// Ensure poolID is not empty
	if poolID == "" {
		return "N/A (ID de Pool inválido)"
	}
	return fmt.Sprintf("https://stellar.expert/explorer/%s/liquidity-pool/%s", network, poolID)
}


func isLiquidityProgramEnabled(lp models.LiquidityProgramConfig) bool {
	return lp.Enabled && (lp.PoolID != "" || len(lp.PoolAssets) > 0)
}

func isHoldingProgramEnabled(hp models.HoldingProgramConfig) bool {
	return hp.Enabled && (hp.MinBalance > 0 || hp.DurationDays > 0)
}

func countActivePrograms(programs []models.RewardProgram) int {
	count := 0
	for _, prog := range programs {
		if prog.IsActive && (isLiquidityProgramEnabled(prog.LiquidityProgram) || isHoldingProgramEnabled(prog.HoldingProgram)) {
			count++
		}
	}
	return count
}

func pollConfigAndRescheduleIfNeeded() {
	// This function now needs access to globalAppCtx to update its Config
	// and to pass to scheduleTasks.
	if globalAppCtx == nil {
		logrus.Error("POLLER: globalAppCtx no inicializado. No se puede verificar la configuración.")
		return
	}

	logrus.Debug("POLLER: Checking config.json...")
	newCfg, err := config.LoadConfigRaw("config.json")
	if err != nil {
		logrus.WithError(err).Error("POLLER: Error reading config for polling check.")
		return
	}

	currentJSON, errMarshalCurrent := json.Marshal(globalAppCtx.Config)
	newJSON, errMarshalNew := json.Marshal(newCfg)
	if errMarshalCurrent != nil || errMarshalNew != nil {
		logrus.Error("POLLER: Error marshaling config for comparison.")
		return
	}

	if string(currentJSON) != string(newJSON) {
		logrus.Warn("POLLER: Detected configuration change. Reloading and rescheduling...")
		globalAppCtx.Config = newCfg // Update the config in globalAppCtx
		globalAppCtx.Calculator.UpdateConfig(globalAppCtx.Config)
		globalAppCtx.PayoutExecutor.UpdateConfig(globalAppCtx.Config)
		logrus.Info("POLLER: Services updated with new configuration.")

		if globalAppCtx.Scheduler != nil {
			globalAppCtx.Scheduler.Stop() // Stop old tasks
			logrus.Info("POLLER: Old scheduler tasks stopped.")
		}
		
		// It's better to create a new scheduler or re-initialize for a clean slate of tasks
		// For simplicity here, we re-use but ensure it's started.
		// If NewScheduler creates a new ticker, stopping and starting is fine.
		// If tasks are just added, ensure old ones are cleared if AddTask doesn't replace.
		// The current scheduler.AddTask seems to replace, which is good.
		globalAppCtx.Scheduler.Start() // Ensure scheduler's internal ticker is running
		logrus.Info("POLLER: Scheduler (re)started.")
		
		scheduleTasks(globalAppCtx) // Re-schedule ALL tasks with the new config
		logrus.Info("POLLER: All tasks rescheduled.")
	} else {
		logrus.Debug("POLLER: No configuration change detected.")
	}
}

func scheduleTasks(appCtx *AppContext) {
	appCtx.Scheduler.AddTask("config_poll", "@every 15s", pollConfigAndRescheduleIfNeeded)
	logrus.Info("Task config_poll scheduled with frequency @every 15s.")

	for _, program := range appCtx.Config.RewardPrograms {
		if program.IsActive {
			// Capture loop variable for closure
			programForCalc := program
			appCtx.Scheduler.AddTask(
				programForCalc.ProgramID+"_calc",
				programForCalc.CalculationFrequency,
				func() {
					var latestProgramDetails models.RewardProgram
					found := false
					// Access the most current config from appCtx at execution time
					for _, p := range appCtx.Config.RewardPrograms {
						if p.ProgramID == programForCalc.ProgramID {
							latestProgramDetails = p
							found = true
							break
						}
					}
					if !found {
						logrus.Errorf("Program %s not found in current configuration for scheduled calc task. Skipping.", programForCalc.ProgramID)
						return
					}
					logrus.Infof("Ejecutando cálculo de recompensas programado para: %s (%s) usando cuenta de distribución: %s...", latestProgramDetails.ProjectName, latestProgramDetails.ProgramID, latestProgramDetails.DistributionAccountPublicKey[:12])
					err := appCtx.Calculator.CalculateRewards(latestProgramDetails)
					if err != nil {
						logrus.WithFields(logrus.Fields{"program_id": latestProgramDetails.ProgramID, "project": latestProgramDetails.ProjectName, "error": err}).Error("Error durante el cálculo de recompensas programado")
					} else {
						logrus.Infof("Cálculo de recompensas programado completado exitosamente para: %s (%s)", latestProgramDetails.ProjectName, latestProgramDetails.ProgramID)
					}
				},
			)
			logrus.Infof("Task %s_calc scheduled with frequency %s.", programForCalc.ProgramID, programForCalc.CalculationFrequency)

			programForPayout := program
			appCtx.Scheduler.AddTask(
				programForPayout.ProgramID+"_payout",
				programForPayout.PayoutFrequency,
				func() {
					var latestProgramDetails models.RewardProgram
					found := false
					for _, p := range appCtx.Config.RewardPrograms {
						if p.ProgramID == programForPayout.ProgramID {
							latestProgramDetails = p
							found = true
							break
						}
					}
					if !found {
						logrus.Errorf("Program %s not found in current configuration for scheduled payout task. Skipping.", programForPayout.ProgramID)
						return
					}
					logrus.Infof("Ejecutando pagos de recompensas programados para: %s (%s) desde cuenta de distribución: %s...", latestProgramDetails.ProjectName, latestProgramDetails.ProgramID, latestProgramDetails.DistributionAccountPublicKey[:12])
					
					appCtx.PayoutExecutor.ClearLastTransactionHashes() // Clear before this scheduled run

					// Check for pending rewards before attempting payouts for scheduled task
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
						return // Exit the scheduled function for this program
					}

					err := appCtx.PayoutExecutor.ExecutePayouts(latestProgramDetails)
					// ExecutePayouts logs individual errors. The returned err is for broader issues.
					if err != nil {
						logrus.WithFields(logrus.Fields{"program_id": latestProgramDetails.ProgramID, "project": latestProgramDetails.ProjectName, "error": err}).Error("Error general durante la configuración de la ejecución de pagos programados")
					} else {
						logrus.Infof("Proceso de ejecución de pagos programados completado para: %s (%s)", latestProgramDetails.ProjectName, latestProgramDetails.ProgramID)
						txHashes := appCtx.PayoutExecutor.GetLastTransactionHashes()
						if len(txHashes) > 0 {
							logrus.Infof("Transacciones de pago exitosas enviadas para %s:", latestProgramDetails.ProjectName)
							for i, txHash := range txHashes {
								logrus.Infof("  Tx %d: %s (Link: %s)", i+1, txHash, getStellarExplorerLink(txHash, appCtx.Config.Network))
							}
						} else {
							// This case implies unpaid rewards existed, but no transactions succeeded.
							logrus.Warnf("No se completó exitosamente ninguna transacción de pago para %s en esta ejecución programada, aunque había recompensas pendientes. Revisar logs para detalles.", latestProgramDetails.ProjectName)
						}
					}
				},
			)
			logrus.Infof("Task %s_payout scheduled with frequency %s.", programForPayout.ProgramID, programForPayout.PayoutFrequency)
		}
	}
}
