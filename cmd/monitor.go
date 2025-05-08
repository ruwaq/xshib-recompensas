package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/munay/xshib-rewards-system/stellar" // Need stellar client for transactions
	"github.com/munay/xshib-rewards-system/ui"     // Need ui for status output
	"github.com/sirupsen/logrus"                   // Added for consistent logging
	"github.com/spf13/cobra"
)

// Color constants are defined in cmd/common.go

// monitorCmd represents the monitor command group
var monitorCmd = &cobra.Command{
	Use:   "monitor",
	Short: "Comandos para monitorear el estado del sistema",
	Long:  `Permite ver el estado de los programas, tareas y transacciones.`,
}

var statusProgramsCmd = &cobra.Command{
	Use:   "status",
	Short: "Muestra el estado de los programas de recompensa",
	Run: func(cmd *cobra.Command, args []string) {
		logrus.Infof("Executing 'monitor status' command")
		appCtx := getAppContext() // Get context
		// Use the existing UI function for formatted output
		statusOutput := ui.GenerateProgramStatusOutput(appCtx)
		fmt.Println(statusOutput)
	},
}

var recentTxQuickCmd = &cobra.Command{
	Use:   "tx-quick",
	Short: "Muestra una vista rápida de las transacciones recientes",
	Run: func(cmd *cobra.Command, args []string) {
		logrus.Infof("Executing 'monitor tx-quick' command")
		appCtx := getAppContext()
		// Replicate logic from handleShowRecentTransactionsQuick
		fmt.Printf("\n%s╭─────────────────────────────────────────╮%s\n", colorBlue, colorReset)
		fmt.Printf("%s│%s     %sTRANSACCIONES RECIENTES%s         %s│%s\n", colorBlue, colorReset, colorBold+colorWhite, colorReset, colorBlue, colorReset)
		fmt.Printf("%s╰─────────────────────────────────────────╯%s\n", colorBlue, colorReset)
		txs, err := stellar.GetRecentTransactions(appCtx.Config.Network)
		if err != nil {
			logrus.Errorf("Error al obtener transacciones para tx-quick: %v", err)
			fmt.Printf("%s✖ Error al obtener transacciones: %v%s\n", colorRed, err, colorReset) // User-facing
			return
		}
		fmt.Printf("Red: %s%s%s | Actualizado: %s%s%s\n\n", colorCyan, strings.ToUpper(appCtx.Config.Network), colorReset, colorCyan, time.Now().Format("2006-01-02 15:04:05"), colorReset)
		if len(txs) == 0 {
			fmt.Printf("%s⚠ No se encontraron transacciones recientes%s\n", colorYellow, colorReset)
		} else {
			fmt.Println("┌────┬─────────────────┬──────────┬─────────────────┬────────────────┐")
			fmt.Printf("│ %sID%s │ %sFECHA/HORA%s     │ %sESTADO%s   │ %sMEMO%s            │ %sHASH%s           │\n", colorBold, colorReset, colorBold, colorReset, colorBold, colorReset, colorBold, colorReset, colorBold, colorReset)
			fmt.Println("├────┼─────────────────┼──────────┼─────────────────┼────────────────┤")
			for i, tx := range txs {
				estadoColor := colorGreen + "✓" + colorReset
				estadoTexto := "EXITOSA"
				if !tx.Successful {
					estadoColor = colorRed + "✖" + colorReset
					estadoTexto = "FALLIDA"
				}
				memo := tx.Memo
				if len(memo) > 15 {
					memo = memo[:12] + "..."
				}
				fmt.Printf("│ %2d │ %s │ %s %-7s │ %-15s │ %s... │\n", i+1, tx.LedgerCloseTime.Format("2006-01-02 15:04"), estadoColor, estadoTexto, memo, tx.Hash[:8])
			}
			fmt.Println("└────┴─────────────────┴──────────┴─────────────────┴────────────────┘")
			fmt.Printf("\n%s•%s Enlaces a transacciones (Stellar.Expert - primeras 3):\n", colorYellow, colorReset)
			for i, tx := range txs {
				if i >= 3 { break }
				hashPrefix := ""
				if len(tx.Hash) >= 8 { hashPrefix = tx.Hash[:8] } else { hashPrefix = tx.Hash }
				fmt.Printf("  Tx %d (Hash: %s%s%s...)\n", i+1, colorWhite, hashPrefix, colorReset)
				// Use common helper from stellar package
				fmt.Printf("     Link: %s%s%s\n", colorCyan, stellar.GetStellarExplorerLink(tx.Hash, appCtx.Config.Network), colorReset)
			}
		}
	},
}

var scheduledTasksCmd = &cobra.Command{
	Use:   "tasks",
	Short: "Muestra el estado de las tareas programadas",
	Run: func(cmd *cobra.Command, args []string) {
		logrus.Infof("Executing 'monitor tasks' command")
		appCtx := getAppContext()
		// Replicate logic from handleShowScheduledTasks
		fmt.Printf("\n%s%s=== Estado de Tareas Programadas (Tiempo Real) ===%s\n", colorBold, colorBlue, colorReset)
		fmt.Printf("Hora actual: %s%s%s\n\n", colorCyan, time.Now().Format("2006-01-02 15:04:05"), colorReset)
		tasks := appCtx.Scheduler.GetTasks()
		if len(tasks) == 0 {
			fmt.Printf("%sNo hay tareas programadas actualmente.%s\n", colorYellow, colorReset)
		} else {
			fmt.Printf("%sID | TIPO       | PROGRAMA          | PRÓXIMA EJECUCIÓN      | TIEMPO RESTANTE%s\n", colorBold, colorReset)
			fmt.Println("---------------------------------------------------------------------------------")
			now := time.Now()
			for i, task := range tasks {
				taskType := "Cálculo"
				taskTypeColor := colorMagenta
				if strings.HasSuffix(task.ID, "_payout") { taskType = "Pago"; taskTypeColor = colorBlue } else if task.ID == "config_poll" { taskType = "Config"; taskTypeColor = colorYellow }
				programID := strings.TrimSuffix(strings.TrimSuffix(task.ID, "_calc"), "_payout")
				timeRemaining := task.NextRun.Sub(now)
				timeRemainingStr := fmt.Sprintf("%02d:%02d:%02d", int(timeRemaining.Hours()), int(timeRemaining.Minutes())%60, int(timeRemaining.Seconds())%60)
				timeColorCode := colorGreen
				if timeRemaining < 5*time.Minute { timeColorCode = colorRed } else if timeRemaining < 30*time.Minute { timeColorCode = colorYellow }
				fmt.Printf("%2d | %s%-10s%s | %-17s | %s%s%s | %s%s%s\n",
					i+1, taskTypeColor, taskType, colorReset, programID,
					colorCyan, task.NextRun.Format("2006-01-02 15:04:05"), colorReset,
					timeColorCode, timeRemainingStr, colorReset)
			}
		}
	},
}

var recentTxDetailedCmd = &cobra.Command{
	Use:   "tx-detailed",
	Short: "Muestra una vista detallada de las transacciones recientes",
	Run: func(cmd *cobra.Command, args []string) {
		logrus.Infof("Executing 'monitor tx-detailed' command")
		appCtx := getAppContext()
		// Replicate logic from handleShowRecentTransactionsDetailed
		fmt.Printf("\n%s⟳ Obteniendo transacciones recientes en tiempo real...%s\n", colorCyan, colorReset)
		txs, err := stellar.GetRecentTransactions(appCtx.Config.Network)
		if err != nil {
			logrus.Errorf("Error al obtener transacciones para tx-detailed: %v", err)
			fmt.Printf("%s✖ Error al obtener transacciones: %v%s\n", colorRed, err, colorReset) // User-facing
			return
		}
		fmt.Print("\033[H\033[2J") // Clear screen after fetching
		fmt.Printf("\n%s%s=== Últimas Transacciones de la Red %s ===%s\n", colorBold, colorBlue, strings.ToUpper(appCtx.Config.Network), colorReset)
		fmt.Printf("Hora actual: %s%s%s | Actualizado en tiempo real\n\n", colorCyan, time.Now().Format("2006-01-02 15:04:05"), colorReset)
		if len(txs) == 0 {
			fmt.Printf("%s⚠ No se encontraron transacciones recientes%s\n", colorYellow, colorReset)
		} else {
			fmt.Printf("%sID | FECHA/HORA       | ESTADO    | MEMO                | ENLACE (Stellar.Expert)%s\n", colorBold, colorReset)
			fmt.Println("---------------------------------------------------------------------------------")
			for i, tx := range txs {
				estadoColor := colorGreen
				estado := "EXITOSA"
				if !tx.Successful { estadoColor = colorRed; estado = "FALLIDA" }
				memo := tx.Memo
				if len(memo) > 15 { memo = memo[:12] + "..." }
				// Use common helper from stellar package
				enlace := stellar.GetStellarExplorerLink(tx.Hash, appCtx.Config.Network)
				fmt.Printf("%2d | %s | %s%-9s%s | %-19s | %s%s%s\n",
					i+1, tx.LedgerCloseTime.Format("2006-01-02 15:04"),
					estadoColor, estado, colorReset, memo,
					colorCyan, enlace, colorReset)
			}
		}
	},
}


func init() {
	rootCmd.AddCommand(monitorCmd)
	monitorCmd.AddCommand(statusProgramsCmd)
	monitorCmd.AddCommand(recentTxQuickCmd)
	monitorCmd.AddCommand(scheduledTasksCmd)
	monitorCmd.AddCommand(recentTxDetailedCmd)
}
