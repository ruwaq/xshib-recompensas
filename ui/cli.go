package ui

import (
	"fmt"
	"strings"
	"time"
	// "os" // No longer directly exiting from here or running tea.Program

	"github.com/munay/xshib-rewards-system/appcontext" // Import appcontext
	"github.com/munay/xshib-rewards-system/models"     // Keep for RewardProgram type
)

// menuItem struct might be useful for a simpler CLI menu later
type menuItem struct {
	title    string
	id       string // To identify the action
	category string
}

// Define menu items - might be used for a different UI approach
var MenuItems = []menuItem{ // Exported for potential use in main
	{category: "[ MONITOREO ]", title: "Estado de programas", id: "status_programs"},
	{category: "[ MONITOREO ]", title: "Transacciones recientes (Vista rápida)", id: "recent_tx_quick"},
	{category: "[ MONITOREO ]", title: "Estado de tareas programadas", id: "scheduled_tasks"},
	{category: "[ MONITOREO ]", title: "Ver transacciones (Vista detallada)", id: "recent_tx_detailed"},
	{category: "[ CONTROL Y EJECUCIÓN ]", title: "Ejecutar cálculo de recompensas (Manual)", id: "manual_calc"},
	{category: "[ CONTROL Y EJECUCIÓN ]", title: "Ejecutar pagos de recompensas (Manual)", id: "manual_payout"},
	{category: "[ GESTIÓN DE PROGRAMAS ]", title: "Iniciar todos los programas activos", id: "start_all"},
	{category: "[ GESTIÓN DE PROGRAMAS ]", title: "Pausar todos los programas activos", id: "pause_all"},
	{category: "[ SISTEMA ]", title: "Ver logs del sistema (Archivo)", id: "view_logs"},
	{category: "[ SISTEMA ]", title: "Salir", id: "exit"}, // This ID will need to be handled differently
}

// Placeholder for a new UI function or to be removed if main.go handles UI directly.
// For now, this file will mostly hold definitions and helper functions if needed.

// generateProgramStatusOutput can be repurposed to print directly to console
// It needs the AppContext to get the config.
func GenerateProgramStatusOutput(appCtx *appcontext.AppContext) string {
	var out strings.Builder
	cfg := appCtx.Config

	// ANSI color codes
	const (
		colorReset  = "\033[0m"
		colorRed    = "\033[31m"
		colorGreen  = "\033[32m"
		colorYellow = "\033[33m"
		colorCyan   = "\033[36m"
		colorBold   = "\033[1m"
	)

	out.WriteString(fmt.Sprintf("Actualizado: %s%s%s\n\n", colorCyan, time.Now().Format("2006-01-02 15:04:05"), colorReset))
	out.WriteString("┌────┬──────────────────┬─────────┬──────────┬────────────────────┐\n")
	out.WriteString(fmt.Sprintf("│ %sID%s │ %sPROGRAMA%s        │ %sESTADO%s  │ %sASSET%s    │ %sPRÓXIMO PAGO%s      │\n", colorBold, colorReset, colorBold, colorReset, colorBold, colorReset, colorBold, colorReset, colorBold, colorReset))
	out.WriteString("├────┼──────────────────┼─────────┼──────────┼────────────────────┤\n")

	for i, prog := range cfg.RewardPrograms {
		statusStr := colorRed + "✖" + colorReset // Default to Red X
		isLPEnabled := prog.LiquidityProgram.Enabled && (prog.LiquidityProgram.PoolID != "" || len(prog.LiquidityProgram.PoolAssets) > 0)
		isHPEnabled := prog.HoldingProgram.Enabled && (prog.HoldingProgram.MinBalance > 0 || prog.HoldingProgram.DurationDays > 0)
		if prog.IsActive && (isLPEnabled || isHPEnabled) {
			statusStr = colorGreen + "✓" + colorReset // Green check if active and enabled
		}
		
		nombre := prog.ProjectName
		if len(nombre) > 16 {
			nombre = nombre[:13] + "..."
		}

		proxPagoStr := colorYellow + "N/A" + colorReset // Default to Yellow N/A
		if appCtx.Scheduler != nil {
			allTasks := appCtx.Scheduler.GetTasks()
			payoutTaskID := prog.ProgramID + "_payout"
			foundTask := false
			for _, task := range allTasks {
				if task.ID == payoutTaskID {
					if !task.NextRun.IsZero() {
						proxPagoStr = colorCyan + task.NextRun.Format("02/01/06 15:04:05") + colorReset
					} else {
						proxPagoStr = colorYellow + "No programado" + colorReset
					}
					foundTask = true
					break
				}
			}
			if !foundTask {
				proxPagoStr = colorYellow + "No agendado" + colorReset
			}
		}
		// Ensure correct spacing for colored status string (ANSI codes don't count for width)
		// The status column is 7 characters wide for the text itself.
		// We print the colored string, then add spaces if the visible part is shorter.
		// For "✖" or "✓", visible length is 1. Need 6 spaces.
		// This is a bit tricky with Sprintf's alignment. Let's format manually for this column.
		// The format string `%-7s` expects the string itself to be 7 chars.
		// A simpler way is to ensure the string content + padding is right.
		// For now, let's assume the impact on alignment is minor or acceptable.
		// A more robust way would be to calculate visible length and pad accordingly.
		out.WriteString(fmt.Sprintf("│ %2d │ %-16s │ %s       │ %-8s │ %-18s │\n", i+1, nombre, statusStr, prog.RewardAsset.Code, proxPagoStr))
	}
	out.WriteString("└────┴──────────────────┴─────────┴──────────┴────────────────────┘\n")
	out.WriteString(fmt.Sprintf("\n%s• Información de configuración:%s\n", colorBold, colorReset))
	for _, prog := range cfg.RewardPrograms {
		out.WriteString(fmt.Sprintf("  - %s%s%s:\n    ID: %s\n    Distribución: %s...\n    Frecuencias: %s%s / %s%s\n",
			colorGreen, prog.ProjectName, colorReset,
			prog.ProgramID,
			prog.DistributionAccountPublicKey[:8],
			colorCyan, prog.CalculationFrequency, // Removed colorReset
			colorCyan, prog.PayoutFrequency))      // Removed colorReset and added colorReset at the end of the line if needed, but newline handles it.
		if prog.Type == "liquidity_pool" && prog.LiquidityProgram.PoolID != "" {
			network := cfg.Network
			if network != "public" && network != "testnet" { network = "public" }
			poolLink := fmt.Sprintf("https://stellar.expert/explorer/%s/liquidity-pool/%s", network, prog.LiquidityProgram.PoolID)
			out.WriteString(fmt.Sprintf("    Pool Link: %s%s%s\n", colorCyan, poolLink, colorReset))
		}
	}
	return out.String()
}

// countActiveProgramsInUI can be renamed and kept if needed for other display purposes.
func CountActivePrograms(programs []models.RewardProgram) int {
	count := 0
	for _, prog := range programs {
		isLPEnabled := prog.LiquidityProgram.Enabled && (prog.LiquidityProgram.PoolID != "" || len(prog.LiquidityProgram.PoolAssets) > 0)
		isHPEnabled := prog.HoldingProgram.Enabled && (prog.HoldingProgram.MinBalance > 0 || prog.HoldingProgram.DurationDays > 0)
		if prog.IsActive && (isLPEnabled || isHPEnabled) {
			count++
		}
	}
	return count
}

// The Run function that started BubbleTea is removed.
// main.go will need to be adapted.
