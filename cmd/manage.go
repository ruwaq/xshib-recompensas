package cmd

import (
	"fmt"
	// "github.com/munay/xshib-rewards-system/models" // Removed unused import
	"github.com/sirupsen/logrus" // Added for logging
	"github.com/spf13/cobra"
)

// Color constants are now defined in cmd/common.go

// manageCmd represents the manage command group
var manageCmd = &cobra.Command{
	Use:   "manage",
	Short: "Comandos para gestionar el estado de los programas",
	Long:  `Permite iniciar o pausar las tareas programadas para todos los programas activos.`,
}

var startAllCmd = &cobra.Command{
	Use:   "start-all",
	Short: "Inicia (resume) las tareas para todos los programas activos",
	Run: func(cmd *cobra.Command, args []string) {
		logrus.Infof("Executing 'manage start-all' command")
		appCtx := getAppContext()
		fmt.Printf("\n%s⟳ Iniciando todos los programas de recompensas...%s\n", colorCyan, colorReset) // User-facing
		programCount := 0
		resumedProgramIDs := []string{}
		for _, prog := range appCtx.Config.RewardPrograms {
			if prog.IsActive && (isLiquidityProgramEnabled(prog.LiquidityProgram) || isHoldingProgramEnabled(prog.HoldingProgram)) {
				appCtx.Scheduler.ResumeTask(prog.ProgramID + "_calc")
				appCtx.Scheduler.ResumeTask(prog.ProgramID + "_payout")
				programCount++
				resumedProgramIDs = append(resumedProgramIDs, prog.ProgramID)
				fmt.Printf("  • %s: %sIniciado%s\n", prog.ProjectName, colorGreen, colorReset) // User-facing
			}
		}
		if programCount > 0 {
			logrus.Infof("%d programas iniciados/resumidos: %v", programCount, resumedProgramIDs)
			fmt.Printf("\n%s✓ %d programas iniciados exitosamente%s\n", colorGreen, programCount, colorReset) // User-facing
		} else {
			logrus.Info("No hay programas activos para iniciar/resumir.")
			fmt.Printf("\n%s⚠ No hay programas activos para iniciar%s\n", colorYellow, colorReset) // User-facing
		}
	},
}

var pauseAllCmd = &cobra.Command{
	Use:   "pause-all",
	Short: "Pausa las tareas para todos los programas activos",
	Run: func(cmd *cobra.Command, args []string) {
		logrus.Infof("Executing 'manage pause-all' command")
		appCtx := getAppContext()
		fmt.Printf("\n%s⟳ Pausando todos los programas de recompensas...%s\n", colorCyan, colorReset) // User-facing
		programCount := 0
		pausedProgramIDs := []string{}
		for _, prog := range appCtx.Config.RewardPrograms {
			if prog.IsActive { // Only pause tasks for programs marked as active in config
				appCtx.Scheduler.PauseTask(prog.ProgramID + "_calc")
				appCtx.Scheduler.PauseTask(prog.ProgramID + "_payout")
				programCount++
				pausedProgramIDs = append(pausedProgramIDs, prog.ProgramID)
				fmt.Printf("  • %s: %sPausado%s\n", prog.ProjectName, colorYellow, colorReset) // User-facing
			}
		}
		if programCount > 0 {
			logrus.Infof("%d conjuntos de tareas de programas pausados: %v", programCount, pausedProgramIDs)
			fmt.Printf("\n%s✓ %d conjuntos de tareas de programas pausados exitosamente%s\n", colorGreen, programCount, colorReset) // User-facing
		} else {
			logrus.Info("No hay programas activos para pausar.")
			fmt.Printf("\n%s⚠ No hay programas activos para pausar%s\n", colorYellow, colorReset) // User-facing
		}
	},
}

func init() {
	rootCmd.AddCommand(manageCmd)
	manageCmd.AddCommand(startAllCmd)
	manageCmd.AddCommand(pauseAllCmd)
}
