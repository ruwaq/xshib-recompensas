package cmd

import (
	"fmt"
	"time" // Added for time.Now()

	// "github.com/munay/xshib-rewards-system/stellar" // No longer needed here, ui.PrintFinalReport handles explorer links
	"github.com/munay/xshib-rewards-system/models" // Added for models.FinalReport
	"github.com/munay/xshib-rewards-system/ui"     // Import for PrintFinalReport
	"github.com/sirupsen/logrus"                   // For logging within command logic
	"github.com/spf13/cobra"
)

// Color constants are defined in cmd/common.go

// controlCmd represents the control command group
var controlCmd = &cobra.Command{
	Use:   "control",
	Short: "Comandos para control y ejecución manual",
	Long:  `Permite ejecutar manualmente el cálculo y pago de recompensas.`,
}

var manualCalcCmd = &cobra.Command{
	Use:   "calculate",
	Short: "Ejecuta el cálculo de recompensas manualmente para un programa",
	Run: func(cmd *cobra.Command, args []string) {
		logrus.Infof("Executing 'control calculate' command")
		appCtx := getAppContext()

		fmt.Printf("\n%s╭─────────────────────────────────────────╮%s\n", colorBlue, colorReset)
		fmt.Printf("%s│%s    %sCÁLCULO MANUAL DE RECOMPENSAS%s    %s│%s\n", colorBlue, colorReset, colorBold+colorWhite, colorReset, colorBlue, colorReset)
		fmt.Printf("%s╰─────────────────────────────────────────╯%s\n", colorBlue, colorReset)

		selectedProgram, err := selectProgramInteractive(appCtx, "calcular recompensas")
		if err != nil {
			logrus.Errorf("Error seleccionando programa para cálculo manual: %v", err)
			fmt.Printf("%sError seleccionando programa: %v%s\n", colorRed, err, colorReset) // User-facing
			return
		}
		if selectedProgram == nil {
			logrus.Info("Cálculo manual cancelado por el usuario.")
			fmt.Println("Operación cancelada.") // User-facing
			return
		}

		logrus.WithFields(logrus.Fields{
			"program_id":   selectedProgram.ProgramID,
			"project_name": selectedProgram.ProjectName,
			"reward_asset": selectedProgram.RewardAsset.Code,
			"dist_account": selectedProgram.DistributionAccountPublicKey[:12],
		}).Info("Iniciando cálculo manual de recompensas")

		fmt.Printf("\n%s⟳ Calculando recompensas para %s%s%s (%sAsset: %s%s%s) desde cuenta %s%s%s...%s\n",
			colorCyan, colorBold, selectedProgram.ProjectName, colorReset+colorCyan,
			colorBold, selectedProgram.RewardAsset.Code, colorReset+colorCyan,
			colorBold, selectedProgram.DistributionAccountPublicKey[:12], colorReset+colorCyan, colorReset)
		fmt.Printf("%s   └── Por favor, espera mientras se completa el proceso...%s\n", colorFaint, colorReset)

		// For manual calculation, we don't proceed to payout, so we don't have a PayoutExecutor report.
		// We should display the skipped details from the calculation directly.
		// Capture all 5 return values, assign unused counts to blank identifier.
		_, skippedCalcDetails, _, _, errCalc := appCtx.Calculator.CalculateRewards(*selectedProgram)
		if errCalc != nil {
			logrus.WithError(errCalc).WithFields(logrus.Fields{
				"program_id":   selectedProgram.ProgramID,
				"project_name": selectedProgram.ProjectName,
			}).Error("Error durante el cálculo manual de recompensas")
			fmt.Printf("\n%s✖ Error durante el cálculo de recompensas para %s: %v%s\n", colorRed, selectedProgram.ProjectName, errCalc, colorReset) 
			fmt.Printf("%s⚠ Revisar logs para detalles completos del error.%s\n", colorYellow, colorReset)                                      
		} else {
			logrus.WithFields(logrus.Fields{
				"program_id":   selectedProgram.ProgramID,
				"project_name": selectedProgram.ProjectName,
			}).Info("Cálculo manual de recompensas completado exitosamente")
			fmt.Printf("\n%s✓ Cálculo de recompensas completado exitosamente.%s\n", colorGreen, colorReset) 
		}
		
		// Display skipped calculation details if any
		if len(skippedCalcDetails) > 0 {
			fmt.Printf("\n%s--- Detalles de Participantes Omitidos en Cálculo (%d) ---%s\n", colorYellow, len(skippedCalcDetails), colorReset)
			// This could be a simplified table or list, as ui.PrintFinalReport is more comprehensive
			// For now, let's just list them simply. A more formatted output can be added to ui package later if needed.
			for _, skip := range skippedCalcDetails {
				fmt.Printf("  Cuenta: %s, Razón: %s, Balance Original: %s, Detalles: %s\n",
					skip.AccountID, skip.Reason, skip.OriginalBalance, skip.Details)
			}
			fmt.Println("----------------------------------------------------")
		}
	},
}

var manualPayoutCmd = &cobra.Command{
	Use:   "payout",
	Short: "Ejecuta los pagos de recompensas manualmente para un programa",
	Run: func(cmd *cobra.Command, args []string) {
		logrus.Infof("Executing 'control payout' command")
		appCtx := getAppContext()
		
		// Manual payout should ideally run calculation first to get the latest state.
		// Or, it should operate on previously cached calculations.
		// For simplicity and to ensure fresh data for manual payout, let's run calculation first.
		// This also allows us to get skippedCalcDetails.

		// (Code for selecting program is above this part)

		fmt.Printf("\n%s╭─────────────────────────────────────────╮%s\n", colorBlue, colorReset)
		fmt.Printf("%s│%s     %sEJECUCIÓN MANUAL DE PAGOS%s       %s│%s\n", colorBlue, colorReset, colorBold+colorWhite, colorReset, colorBlue, colorReset)
		fmt.Printf("%s╰─────────────────────────────────────────╯%s\n", colorBlue, colorReset)

		selectedProgram, err := selectProgramInteractive(appCtx, "ejecutar pagos")
		if err != nil {
			logrus.Errorf("Error seleccionando programa para ejecución manual de pagos: %v", err)
			fmt.Printf("%sError seleccionando programa: %v%s\n", colorRed, err, colorReset) // User-facing
			return
		}
		if selectedProgram == nil {
			logrus.Info("Ejecución manual de pagos cancelada por el usuario.")
			fmt.Println("Operación cancelada.") // User-facing
			return
		}

		// Check for secret key before proceeding with payout
		if selectedProgram.DistributionAccountSecretKey == "" {
			errMsg := fmt.Sprintf("La clave secreta para el programa %s (%s) no está configurada en las variables de entorno. No se pueden ejecutar los pagos.", selectedProgram.ProjectName, selectedProgram.ProgramID)
			logrus.Error(errMsg)
			fmt.Printf("\n%s✖ %s%s\n", colorRed, errMsg, colorReset)
			return
		}


		logrus.WithFields(logrus.Fields{
			"program_id":   selectedProgram.ProgramID,
			"project_name": selectedProgram.ProjectName,
			"reward_asset": selectedProgram.RewardAsset.Code,
			"dist_account": selectedProgram.DistributionAccountPublicKey[:12],
		}).Info("Iniciando ejecución manual de pagos")

		fmt.Printf("\n%s⟳ Ejecutando pagos para %s%s%s desde cuenta %s%s%s...%s\n",
			colorCyan, colorBold, selectedProgram.ProjectName, colorReset+colorCyan,
			colorBold, selectedProgram.DistributionAccountPublicKey[:12], colorReset+colorCyan, colorReset)
		fmt.Printf("%s   └── Por favor, espera mientras se completa el proceso...%s\n", colorFaint, colorReset)

		appCtx.PayoutExecutor.ClearLastTransactionHashes()

		pendingRewards := appCtx.PayoutsCache.GetRewards(selectedProgram.ProgramID)
		unpaidRewardsExist := false
		for _, r := range pendingRewards {
			if !r.Paid {
				unpaidRewardsExist = true
				break
			}
		}

		if !unpaidRewardsExist {
			logrus.WithField("program_id", selectedProgram.ProgramID).Info("No hay recompensas pendientes de pago para este programa en ejecución manual.")
			fmt.Printf("\n%sℹ No hay recompensas pendientes de pago para este programa.%s\n", colorYellow, colorReset) // User-facing
			return
		}

		// Run calculation first to get current payouts and skipped details
		logrus.Infof("Ejecutando cálculo previo para el pago manual del programa: %s", selectedProgram.ProgramID)
		// Capture all 5 return values
		_, skippedCalcDetailsPayout, initialConsideredPayout, eligiblePayout, errCalcPayout := appCtx.Calculator.CalculateRewards(*selectedProgram)
		if errCalcPayout != nil {
			logrus.WithError(errCalcPayout).Errorf("Error durante el cálculo previo para el pago manual del programa %s. No se procederá con el pago.", selectedProgram.ProgramID)
			fmt.Printf("\n%s✖ Error en cálculo previo: %v. No se puede proceder con el pago.%s\n", colorRed, errCalcPayout, colorReset)
			// Optionally display skippedCalcDetailsPayout here if relevant despite error
			// If calc fails, create a minimal report to show these skips
			minimalReport := models.FinalReport{
				ProgramSummary: models.ProgramExecutionSummary{
					ProgramID:                   selectedProgram.ProgramID,
					ProgramName:                 selectedProgram.ProjectName,
					RewardAsset:                 selectedProgram.RewardAsset,
					ExecutionStartTime:          time.Now(), // Or a more relevant start time
					Status:                      "CALCULATION_FAILED_PRE_PAYOUT",
					TotalParticipantsConsidered: initialConsideredPayout, // Use count even if calc failed
					TotalParticipantsEligible:   eligiblePayout,      // Use count even if calc failed
				},
				CalculationSkips: skippedCalcDetailsPayout,
			}
			minimalReport.ProgramSummary.ExecutionEndTime = time.Now()
			ui.PrintFinalReport(minimalReport, appCtx.Config.Network)
			return
		}
		logrus.Infof("Cálculo previo para pago manual completado para %s. Omitidos en cálculo: %d", selectedProgram.ProgramID, len(skippedCalcDetailsPayout))


		payoutExecReport, executionErr := appCtx.PayoutExecutor.ExecutePayouts(appCtx.Config, *selectedProgram)
		
		if executionErr != nil {
			logrus.WithError(executionErr).WithFields(logrus.Fields{
				"program_id": selectedProgram.ProgramID,
			}).Error("Error general durante la ejecución manual de pagos")
		} else {
			logrus.WithFields(logrus.Fields{
				"program_id": selectedProgram.ProgramID,
			}).Info("Proceso de ejecución de pagos manuales completado.")
		}

		// Combine calculation skips with the payout execution report
		payoutExecReport.CalculationSkips = skippedCalcDetailsPayout
		// Populate participant counts from calculation phase
		payoutExecReport.ProgramSummary.TotalParticipantsConsidered = initialConsideredPayout
		payoutExecReport.ProgramSummary.TotalParticipantsEligible = eligiblePayout
		ui.PrintFinalReport(payoutExecReport, appCtx.Config.Network)
		
		// The old summary logic below is now covered by PrintFinalReport.
		// txHashes := appCtx.PayoutExecutor.GetLastTransactionHashes()
		// if len(txHashes) > 0 { ... }
		// fmt.Printf("\n%s--- Resumen de Pagos ---%s\n", colorBold, colorReset) 
		// ... etc.

		// Optionally, still fetch and display post-payout balance if desired,
		// or integrate this into PrintFinalReport if it's always needed.
		// For now, keeping it separate as it's a post-summary action.
		fmt.Printf("\n%s--- Saldo Post-Pago Cuenta Distribución ---%s\n", colorBold, colorReset)
		distBalance, err := appCtx.PayoutExecutor.FetchDistributionAccountBalance(appCtx.Config, selectedProgram.DistributionAccountPublicKey, selectedProgram.RewardAsset)
		if err != nil {
			logrus.WithError(err).WithFields(logrus.Fields{
				"program_id":   selectedProgram.ProgramID,
				"dist_account": selectedProgram.DistributionAccountPublicKey,
				"asset":        selectedProgram.RewardAsset.Code,
			}).Error("Error al obtener saldo de la cuenta de distribución después del pago manual")
			fmt.Printf("• Saldo Wallet (%s): %sError al obtener saldo: %v%s\n", selectedProgram.RewardAsset.Code, colorRed, err, colorReset)
		} else {
			logrus.WithFields(logrus.Fields{
				"program_id":   selectedProgram.ProgramID,
				"dist_account": selectedProgram.DistributionAccountPublicKey,
				"asset":        selectedProgram.RewardAsset.Code,
				"balance":      distBalance,
			}).Info("Saldo de la cuenta de distribución después del pago manual")
			fmt.Printf("• Saldo Wallet (%s): %s%s%s\n", selectedProgram.RewardAsset.Code, colorGreen, distBalance, colorReset)
		}
		fmt.Println("------------------------------------------")
		fmt.Println("\nProceso de ejecución de pagos manuales finalizado.")
	},
}

func init() {
	rootCmd.AddCommand(controlCmd)
	controlCmd.AddCommand(manualCalcCmd)
	controlCmd.AddCommand(manualPayoutCmd)
}
