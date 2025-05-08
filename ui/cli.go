package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/munay/xshib-rewards-system/appcontext" // Import appcontext
	"github.com/munay/xshib-rewards-system/models"     // Keep for RewardProgram type
	"github.com/munay/xshib-rewards-system/scheduler"  // Import scheduler package
)

// ANSI color codes - Define them here if not already common
const (
	colorReset   = "\033[0m"
	colorRed     = "\033[31m"
	colorGreen   = "\033[32m"
	colorYellow  = "\033[33m"
	colorBlue    = "\033[34m"
	colorMagenta = "\033[35m" // Added for consistency
	colorCyan    = "\033[36m"
	colorWhite   = "\033[37m" // Added for consistency
	colorBold    = "\033[1m"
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

// formatDurationCountdown formats time.Duration into a human-readable countdown string with color.
func formatDurationCountdown(d time.Duration) string {
	if d < 0 {
		// If the time has passed, indicate it clearly
		return colorRed + "Ahora/Pasado" + colorReset
	}

	var colorCode string
	if d < 1*time.Minute {
		colorCode = colorRed // Less than 1 min
	} else if d < 10*time.Minute {
		colorCode = colorYellow // Less than 10 mins
	} else {
		colorCode = colorGreen // 10 mins or more
	}

	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60

	var parts []string
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%dd", days))
	}
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%dh", hours))
	}
	if minutes > 0 {
		parts = append(parts, fmt.Sprintf("%dm", minutes))
	}
	// Only show seconds if duration is less than a minute or if it's the only unit left
	if d < 1*time.Minute || (days == 0 && hours == 0 && minutes == 0 && seconds > 0) {
		parts = append(parts, fmt.Sprintf("%ds", seconds))
	}

	if len(parts) == 0 {
		// Should ideally not happen if d >= 0, but handle just in case
		return colorCode + "< 1s" + colorReset
	}

	// Join the first two parts for brevity if more than two exist
	if len(parts) > 2 {
		parts = parts[:2]
	}

	return colorCode + strings.Join(parts, " ") + colorReset
}

// GenerateProgramStatusOutput generates the formatted string for program status.
func GenerateProgramStatusOutput(appCtx *appcontext.AppContext) string {
	var out strings.Builder
	cfg := appCtx.Config
	now := time.Now()

	out.WriteString(fmt.Sprintf("Actualizado: %s%s%s\n\n", colorCyan, now.Format("2006-01-02 15:04:05"), colorReset))
	// Added new column "PRÓX. PAGO (EN)" - Adjust widths
	// Original widths: 4 | 18 | 9 | 10 | 20 | = 61 + 6 separators = 67
	// New widths:      4 | 18 | 9 | 10 | 20 | 15 | = 76 + 7 separators = 83
	out.WriteString("┌────┬──────────────────┬─────────┬──────────┬────────────────────┬─────────────────┐\n")
	out.WriteString(fmt.Sprintf("│ %sID%s │ %sPROGRAMA%s        │ %sESTADO%s  │ %sASSET%s    │ %sPRÓXIMO PAGO%s      │ %sPRÓX. PAGO (EN)%s │\n",
		colorBold, colorReset, colorBold, colorReset, colorBold, colorReset, colorBold, colorReset, colorBold, colorReset, colorBold, colorReset))
	out.WriteString("├────┼──────────────────┼─────────┼──────────┼────────────────────┼─────────────────┤\n")

	// Get tasks once outside the loop for efficiency
	var allTasks []scheduler.Task // Use scheduler.Task
	if appCtx.Scheduler != nil {
		allTasks = appCtx.Scheduler.GetTasks()
	}
	tasksMap := make(map[string]scheduler.Task) // Use scheduler.Task
	for _, task := range allTasks {
		tasksMap[task.ID] = task
	}

	for i, prog := range cfg.RewardPrograms {
		statusStr := colorRed + "✖ Inactivo" + colorReset // Default to Red X + Text
		isLPEnabled := prog.LiquidityProgram.Enabled && (prog.LiquidityProgram.PoolID != "" || len(prog.LiquidityProgram.PoolAssets) > 0)
		isHPEnabled := prog.HoldingProgram.Enabled && (prog.HoldingProgram.MinBalance > 0 || prog.HoldingProgram.DurationDays > 0)
		if prog.IsActive && (isLPEnabled || isHPEnabled) {
			statusStr = colorGreen + "✓ Activo" + colorReset // Green check + Text
		}

		nombre := prog.ProjectName
		if len(nombre) > 16 {
			nombre = nombre[:13] + "..."
		}

		proxPagoStr := colorYellow + "N/A" + colorReset         // Default next run time string
		countdownStr := colorYellow + "N/A" + colorReset        // Default countdown string
		payoutTaskID := prog.ProgramID + "_payout"

		if task, found := tasksMap[payoutTaskID]; found {
			if !task.NextRun.IsZero() {
				proxPagoStr = colorCyan + task.NextRun.Format("02/01/06 15:04:05") + colorReset
				timeRemaining := task.NextRun.Sub(now)
				countdownStr = formatDurationCountdown(timeRemaining)
			} else {
				proxPagoStr = colorYellow + "No programado" + colorReset
				countdownStr = colorYellow + "No programado" + colorReset
			}
		} else {
			proxPagoStr = colorYellow + "No agendado" + colorReset
			countdownStr = colorYellow + "No agendado" + colorReset
		}

		// Manual alignment for status column (9 chars wide)
		statusVisibleLen := 7 // Length of "✓ Activo" or "✖ Inactivo"
		statusPadding := strings.Repeat(" ", 9-statusVisibleLen)

		// Format the row with the new countdown column
		out.WriteString(fmt.Sprintf("│ %2d │ %-16s │ %s%s │ %-8s │ %-18s │ %-15s │\n",
			i+1,
			nombre,
			statusStr, statusPadding, // Status + padding
			prog.RewardAsset.Code,
			proxPagoStr,  // Next run time
			countdownStr, // Countdown
		))
	}
	out.WriteString("└────┴──────────────────┴─────────┴──────────┴────────────────────┴─────────────────┘\n")
	out.WriteString(fmt.Sprintf("\n%s• Información de configuración:%s\n", colorBold, colorReset))
	for _, prog := range cfg.RewardPrograms {
		out.WriteString(fmt.Sprintf("  - %s%s%s:\n    ID: %s\n    Distribución: %s...\n    Frecuencias: %s%s / %s%s\n",
			colorGreen, prog.ProjectName, colorReset,
			prog.ProgramID,
			prog.DistributionAccountPublicKey[:8],
			colorCyan, prog.CalculationFrequency,
			colorCyan, prog.PayoutFrequency))
		if prog.Type == "liquidity_pool" && prog.LiquidityProgram.PoolID != "" {
			network := cfg.Network
			if network != "public" && network != "testnet" { network = "public" } // Default to public if invalid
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
