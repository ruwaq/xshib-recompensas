package cmd

import (
	"errors" // Still needed for custom error
	"fmt"    // Still needed for initial message

	"github.com/manifoldco/promptui" // Added for interactive prompts
	"github.com/munay/xshib-rewards-system/appcontext"
	"github.com/munay/xshib-rewards-system/models"
	"github.com/sirupsen/logrus" // Needed for logging in helpers
)

// Shared ANSI color codes
const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorBlue   = "\033[34m"
	colorMagenta= "\033[35m"
	colorCyan   = "\033[36m"
	colorWhite  = "\033[37m"
	colorBold   = "\033[1m"
	colorFaint  = "\033[2m"
)

// isLiquidityProgramEnabled checks if the LP config is valid and enabled.
// (Copied from main.go)
func isLiquidityProgramEnabled(lp models.LiquidityProgramConfig) bool {
	return lp.Enabled && (lp.PoolID != "" || len(lp.PoolAssets) > 0)
}

// isHoldingProgramEnabled checks if the HP config is valid and enabled.
// (Copied from main.go)
func isHoldingProgramEnabled(hp models.HoldingProgramConfig) bool {
	return hp.Enabled // A holding program is enabled if its "enabled" flag is true. DurationDays can be 0.
}

// selectProgramInteractive prompts the user to select an active program using promptui.
func selectProgramInteractive(appCtx *appcontext.AppContext, actionVerb string) (*models.RewardProgram, error) {
	var trulyActivePrograms []models.RewardProgram
	var programDisplayNames []string

	for _, prog := range appCtx.Config.RewardPrograms {
		if prog.IsActive && (isLiquidityProgramEnabled(prog.LiquidityProgram) || isHoldingProgramEnabled(prog.HoldingProgram)) {
			trulyActivePrograms = append(trulyActivePrograms, prog)
			// Format for display, including color codes (promptui supports them)
			displayName := fmt.Sprintf("%s%s%s (Asset: %s%s%s, Tipo: %s%s%s)",
				colorGreen, prog.ProjectName, colorReset,
				colorCyan, prog.RewardAsset.Code, colorReset,
				colorMagenta, prog.Type, colorReset,
			)
			programDisplayNames = append(programDisplayNames, displayName)
		}
	}

	if len(trulyActivePrograms) == 0 {
		// Log this event as well
		logrus.Warnf("Intento de seleccionar programa para '%s', pero no hay programas activos.", actionVerb)
		fmt.Printf("\n%s⚠ No hay programas verdaderamente activos disponibles para %s.%s\n", colorYellow, actionVerb, colorReset)
		return nil, nil // Not an error, just no programs to select
	}

	// Add a "Cancel" option
	cancelOption := fmt.Sprintf("%sCancelar Operación%s", colorRed, colorReset)
	programDisplayNames = append(programDisplayNames, cancelOption)

	prompt := promptui.Select{
		Label: fmt.Sprintf("Selecciona el programa para %s (usa las flechas y Enter)", actionVerb),
		Items: programDisplayNames,
		Size:  10, // Show up to 10 items at a time
		Templates: &promptui.SelectTemplates{
			Label:    "{{ . }}?",
			Active:   fmt.Sprintf("%s▸ {{ . | cyan | bold }}%s", colorGreen, colorReset), // Active item styling
			Inactive: "  {{ . }}",
			Selected: fmt.Sprintf("%s✔ Programa seleccionado: {{ . | green }}%s", colorGreen, colorReset),
		},
	}

	index, _, err := prompt.Run()

	if err != nil {
		if errors.Is(err, promptui.ErrInterrupt) {
			logrus.Info("Selección de programa cancelada por el usuario (Ctrl+C).")
			fmt.Println("\nOperación cancelada por el usuario.")
			return nil, nil // User pressed Ctrl+C
		}
		logrus.WithError(err).Error("Error durante la selección de programa con promptui.")
		fmt.Printf("%s✖ Error en la selección: %v%s\n", colorRed, err, colorReset)
		return nil, err // Other error
	}

	// Check if "Cancel" was selected
	if index == len(trulyActivePrograms) { // "Cancel" is the last item
		logrus.Info("Selección de programa cancelada por el usuario (eligió 'Cancelar').")
		fmt.Println("\nOperación cancelada.")
		return nil, nil // User selected cancel
	}

	selectedProgram := &trulyActivePrograms[index]
	logrus.Infof("Usuario seleccionó el programa '%s' (%s) para '%s'", selectedProgram.ProjectName, selectedProgram.ProgramID, actionVerb)
	return selectedProgram, nil
}

// getStellarExplorerLink is defined in stellar/client.go

// Note: Color constants are assumed to be defined in other cmd files or root.go
// If not, they should be defined here or in a dedicated constants file.
