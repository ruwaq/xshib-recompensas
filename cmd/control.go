package cmd

import (
	"fmt"
	"github.com/munay/xshib-rewards-system/stellar" // Added for GetStellarExplorerLink
	"github.com/sirupsen/logrus"                    // For logging within command logic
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

		err = appCtx.Calculator.CalculateRewards(*selectedProgram)
		if err != nil {
			logrus.WithError(err).WithFields(logrus.Fields{
				"program_id":   selectedProgram.ProgramID,
				"project_name": selectedProgram.ProjectName,
			}).Error("Error durante el cálculo manual de recompensas")
			fmt.Printf("\n%s✖ Error durante el cálculo de recompensas para %s: %v%s\n", colorRed, selectedProgram.ProjectName, err, colorReset) // User-facing
			fmt.Printf("%s⚠ Revisar logs para detalles completos del error.%s\n", colorYellow, colorReset)                                      // User-facing
		} else {
			logrus.WithFields(logrus.Fields{
				"program_id":   selectedProgram.ProgramID,
				"project_name": selectedProgram.ProjectName,
			}).Info("Cálculo manual de recompensas completado exitosamente")
			fmt.Printf("\n%s✓ Cálculo de recompensas completado exitosamente.%s\n", colorGreen, colorReset) // User-facing
		}
	},
}

var manualPayoutCmd = &cobra.Command{
	Use:   "payout",
	Short: "Ejecuta los pagos de recompensas manualmente para un programa",
	Run: func(cmd *cobra.Command, args []string) {
		logrus.Infof("Executing 'control payout' command")
		appCtx := getAppContext()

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

		executionErr := appCtx.PayoutExecutor.ExecutePayouts(*selectedProgram) // This function should internally handle secret key usage
		txHashes := appCtx.PayoutExecutor.GetLastTransactionHashes()

		if executionErr != nil {
			logrus.WithError(executionErr).WithFields(logrus.Fields{
				"program_id": selectedProgram.ProgramID,
			}).Error("Error general durante la ejecución manual de pagos")
			fmt.Printf("\n%s✖ Error al iniciar el proceso de pagos: %v%s\n", colorRed, executionErr, colorReset) // User-facing
		}

		if len(txHashes) > 0 {
			logrus.WithFields(logrus.Fields{
				"program_id": selectedProgram.ProgramID,
				"tx_count":   len(txHashes),
			}).Info("Transacciones de pago enviadas manualmente")
			fmt.Printf("\n%s✓ Transacciones de pago enviadas:%s\n", colorGreen, colorReset) // User-facing
			for i, txHash := range txHashes {
				fmt.Printf("  %d. Hash: %s%s%s\n", i+1, colorWhite, txHash, colorReset) // User-facing
				fmt.Printf("     Link: %s%s%s\n", colorCyan, stellar.GetStellarExplorerLink(txHash, appCtx.Config.Network), colorReset) // User-facing
			}
		} else if executionErr == nil { // Only show this if there wasn't a general executionErr but still no txHashes
			logrus.WithField("program_id", selectedProgram.ProgramID).Warn("No se completó exitosamente ninguna transacción de pago en ejecución manual, aunque no hubo error general.")
			fmt.Printf("\n%s✖ No se completó exitosamente ninguna transacción de pago.%s\n", colorRed, colorReset) // User-facing
			fmt.Printf("%s   Revisar logs para detalles de errores individuales en los intentos de pago.%s\n", colorYellow, colorReset) // User-facing
		}


		fmt.Printf("\n%s--- Resumen de Pagos ---%s\n", colorBold, colorReset) // User-facing
		totalDistributed, uniqueWalletsPaid := appCtx.PayoutExecutor.GetPayoutSummary()
		logrus.WithFields(logrus.Fields{
			"program_id":        selectedProgram.ProgramID,
			"total_distributed": totalDistributed,
			"unique_wallets":    uniqueWalletsPaid,
			"reward_asset":      selectedProgram.RewardAsset.Code,
		}).Info("Resumen de pagos manuales")
		fmt.Printf("• Total Distribuido: %s%.7f %s%s\n", colorGreen, totalDistributed, selectedProgram.RewardAsset.Code, colorReset) // User-facing
		fmt.Printf("• Wallets Únicas Pagadas: %s%d%s\n", colorGreen, uniqueWalletsPaid, colorReset)                                 // User-facing

		distBalance, err := appCtx.PayoutExecutor.FetchDistributionAccountBalance(selectedProgram.DistributionAccountPublicKey, selectedProgram.RewardAsset)
		if err != nil {
			logrus.WithError(err).WithFields(logrus.Fields{
				"program_id":   selectedProgram.ProgramID,
				"dist_account": selectedProgram.DistributionAccountPublicKey,
				"asset":        selectedProgram.RewardAsset.Code,
			}).Error("Error al obtener saldo de la cuenta de distribución después del pago manual")
			fmt.Printf("• Saldo Wallet Distribución (%s): %sError al obtener saldo: %v%s\n", selectedProgram.RewardAsset.Code, colorRed, err, colorReset) // User-facing
		} else {
			logrus.WithFields(logrus.Fields{
				"program_id":   selectedProgram.ProgramID,
				"dist_account": selectedProgram.DistributionAccountPublicKey,
				"asset":        selectedProgram.RewardAsset.Code,
				"balance":      distBalance,
			}).Info("Saldo de la cuenta de distribución después del pago manual")
			fmt.Printf("• Saldo Wallet Distribución (%s): %s%s%s\n", selectedProgram.RewardAsset.Code, colorGreen, distBalance, colorReset) // User-facing
		}
		fmt.Println("-------------------------") // User-facing
		fmt.Println("\nProceso de ejecución de pagos manuales finalizado.") // User-facing
	},
}

func init() {
	rootCmd.AddCommand(controlCmd)
	controlCmd.AddCommand(manualCalcCmd)
	controlCmd.AddCommand(manualPayoutCmd)
}
