package ui

import (
	"fmt"
	"os" // For tablewriter output
	"sort" // Added for sorting
	"strings"
	"time"

	"github.com/munay/xshib-rewards-system/models"
	"github.com/munay/xshib-rewards-system/stellar"
	"github.com/olekukonko/tablewriter" // For formatted tables
	"github.com/shopspring/decimal"      // For precise arithmetic
)

// ANSI color codes (consider moving to a common constants package if used elsewhere in ui)
const (
	ColorReset  = "\033[0m"
	ColorRed    = "\033[31m"
	ColorGreen  = "\033[32m"
	ColorYellow = "\033[33m"
	ColorBlue   = "\033[34m"
	ColorCyan   = "\033[36m"
	ColorWhite  = "\033[97m"
	ColorBold   = "\033[1m"
	ColorFaint  = "\033[2m"
)

// PrintFinalReport displays the execution summary report in a user-friendly format.
func PrintFinalReport(report models.FinalReport, network string) {
	fmt.Printf("\n%s%s--- Resumen Final de Ejecución del Programa ---%s\n", ColorBold, ColorBlue, ColorReset)

	ps := report.ProgramSummary
	fmt.Printf("%sPrograma:%s %s (%s)\n", ColorBold, ColorReset, ps.ProgramName, ps.ProgramID)
	fmt.Printf("%sEstado General:%s %s\n", ColorBold, ColorReset, formatProgramStatus(ps.Status))
	fmt.Printf("%sActivo de Recompensa:%s %s\n", ColorBold, ColorReset, ps.RewardAsset.Code)
	if ps.Criteria != "" {
		fmt.Printf("%sCriterios:%s %s\n", ColorBold, ColorReset, ps.Criteria)
	}
	fmt.Printf("%sInicio Ejecución:%s %s\n", ColorBold, ColorReset, ps.ExecutionStartTime.Format(time.RFC1123))
	fmt.Printf("%sFin Ejecución:%s %s\n", ColorBold, ColorReset, ps.ExecutionEndTime.Format(time.RFC1123))
	fmt.Printf("%sDuración:%s %s\n", ColorBold, ColorReset, ps.ExecutionEndTime.Sub(ps.ExecutionStartTime).Round(time.Millisecond).String())

	fmt.Printf("\n%s%sEstadísticas de Pagos:%s\n", ColorBold, ColorCyan, ColorReset)
	totalCalculatedDec, errCalc := decimal.NewFromString(ps.TotalAmountCalculated)
	totalDistributedDec, errDist := decimal.NewFromString(ps.TotalAmountDistributed)

	fmt.Printf("  Monto Total Calculado: %s%s %s%s\n", ColorBold, ps.TotalAmountCalculated, ps.RewardAsset.Code, ColorReset)
	fmt.Printf("  Monto Total Distribuido: %s%s %s%s\n", ColorBold, ps.TotalAmountDistributed, ps.RewardAsset.Code, ColorReset)

	if errCalc == nil && errDist == nil {
		remainingTokens := totalCalculatedDec.Sub(totalDistributedDec)
		fmt.Printf("  Monto Tokens Restantes (No Entregados): %s%s %s%s\n", ColorBold, remainingTokens.StringFixed(7), ps.RewardAsset.Code, ColorReset)
	} else {
		fmt.Printf("  Monto Tokens Restantes (No Entregados): %sError al calcular%s\n", ColorRed, ColorReset)
	}

	fmt.Printf("  Participantes Considerados (Inicial): %s%d%s\n", ColorBold, ps.TotalParticipantsConsidered, ColorReset)
	fmt.Printf("  Participantes Elegibles (Post-Filtros Calc): %s%d%s\n", ColorBold, ps.TotalParticipantsEligible, ColorReset)
	fmt.Printf("  Billeteras Únicas Pagadas: %s%d%s\n", ColorBold, ps.UniqueWalletsPaid, ColorReset)
	fmt.Printf("  Pagos Intentados (Executor): %s%d%s\n", ColorBold, ps.TotalPaymentsAttempted, ColorReset)
	fmt.Printf("  Pagos Exitosos: %s%s%d%s\n", ColorGreen, ColorBold, ps.TotalPaymentsSuccessful, ColorReset)
	fmt.Printf("  Pagos Fallidos (Total Executor): %s%s%d%s\n", ColorRed, ColorBold, ps.TotalPaymentsFailed, ColorReset)
	fmt.Printf("    - Fallos Pre-Envío (Executor): %s%d%s\n", ColorYellow, len(report.PreSubmissionFailures), ColorReset)
	fmt.Printf("    - Fallos Post-Envío (en Lote Executor): %s%d%s\n", ColorYellow, len(report.PostSubmissionFailures), ColorReset)

	if len(report.TransactionBatches) > 0 {
		fmt.Printf("\n%s%sResumen de Lotes de Transacciones Enviadas (%d):%s\n", ColorBold, ColorCyan, len(report.TransactionBatches), ColorReset)
		for i, batch := range report.TransactionBatches {
			fmt.Printf("%sLote %d:%s\n", ColorBold, i+1, ColorReset)
			fmt.Printf("  ID Transacción: %s%s%s\n", ColorYellow, batch.TransactionID, ColorReset)
			fmt.Printf("  Enlace Explorador: %s%s%s\n", ColorFaint, stellar.GetStellarExplorerLink(batch.TransactionID, network), ColorReset)
			fmt.Printf("  Estado del Lote: %s\n", formatBatchStatus(batch.BatchStatus))
			fmt.Printf("  Timestamp: %s\n", batch.Timestamp.Format(time.RFC1123))
			if batch.RawError != "" {
				fmt.Printf("  Error del Lote: %s%s%s\n", ColorRed, batch.RawError, ColorReset)
			}
			if len(batch.PaymentsAttempted) > 0 {
				// Prepare data for sorting successful payments
				type paymentWithPercentage struct {
					models.PaymentDetail
					Percentage decimal.Decimal
				}
				
				var successfulPayments []paymentWithPercentage
				var otherPayments []models.PaymentDetail // Failed, skipped, etc.

				for _, payment := range batch.PaymentsAttempted {
					if payment.Status == "SUCCESSFUL" && errCalc == nil && !totalCalculatedDec.IsZero() {
						paymentAmountDec, errPay := decimal.NewFromString(payment.Amount)
						if errPay == nil {
							percentage := paymentAmountDec.Div(totalCalculatedDec).Mul(decimal.NewFromInt(100))
							successfulPayments = append(successfulPayments, paymentWithPercentage{
								PaymentDetail: payment,
								Percentage:    percentage,
							})
						} else {
							// Should not happen if amount was validated before, but handle
							otherPayments = append(otherPayments, payment)
						}
					} else {
						otherPayments = append(otherPayments, payment)
					}
				}

				// Sort successful payments by percentage, descending
				sort.SliceStable(successfulPayments, func(i, j int) bool {
					return successfulPayments[i].Percentage.GreaterThan(successfulPayments[j].Percentage)
				})

				// Create a small table for payments in this batch
				paymentTable := tablewriter.NewWriter(os.Stdout)
				paymentTable.SetHeader([]string{"Receptor", "Monto Entregado", "% del Total Calculado", "Estado"})
				paymentTable.SetColumnAlignment([]int{tablewriter.ALIGN_LEFT, tablewriter.ALIGN_RIGHT, tablewriter.ALIGN_RIGHT, tablewriter.ALIGN_LEFT})
				paymentTable.SetBorder(true)
				paymentTable.SetRowLine(true)


				// Add sorted successful payments to the table
				for _, pwp := range successfulPayments {
					paymentTable.Append([]string{
						pwp.Recipient,
						fmt.Sprintf("%s %s", pwp.Amount, pwp.Asset.Code),
						fmt.Sprintf("%.2f%%", pwp.Percentage.InexactFloat64()),
						formatPaymentStatus(pwp.Status),
					})
				}
				
				// Add other (non-successful) payments to the table
				for _, payment := range otherPayments {
					paymentTable.Append([]string{
						payment.Recipient,
						fmt.Sprintf("%s %s", payment.Amount, payment.Asset.Code),
						"N/A", // Percentage not applicable or calculable
						formatPaymentStatus(payment.Status),
					})
				}
				
				// Indent the table slightly
				fmt.Println("    Pagos en este Lote:")
				// paymentTable.SetAlignment(tablewriter.ALIGN_LEFT) // This aligns the whole table, not individual columns. Column alignment is set above.
				paymentTable.Render() // Render the table for payments in this batch
				fmt.Println() // Add a newline after the table
			}
		}
	} else {
		fmt.Printf("\n%s%sNo se enviaron lotes de transacciones.%s\n", ColorBold, ColorYellow, ColorReset)
	}

	if len(report.CalculationSkips) > 0 {
		fmt.Printf("\n%s%sDetalle de Participantes Omitidos en Cálculo (%d):%s\n", ColorBold, ColorYellow, len(report.CalculationSkips), ColorReset)
		skipTable := tablewriter.NewWriter(os.Stdout)
		skipTable.SetHeader([]string{"#", "Cuenta", "Balance Original", "Razón Omisión", "Detalles"})
		skipTable.SetColumnAlignment([]int{tablewriter.ALIGN_RIGHT, tablewriter.ALIGN_LEFT, tablewriter.ALIGN_RIGHT, tablewriter.ALIGN_LEFT, tablewriter.ALIGN_LEFT})
		skipTable.SetRowLine(true)
		for idx, skip := range report.CalculationSkips {
			skipTable.Append([]string{
				fmt.Sprintf("%d", idx+1),
				skip.AccountID,
				skip.OriginalBalance,
				skip.Reason,
				truncateString(skip.Details, 40),
			})
		}
		skipTable.Render()
	}

	if len(report.PreSubmissionFailures) > 0 {
		fmt.Printf("\n%s%sDetalle de Fallos Pre-Envío (Executor) (%d):%s\n", ColorBold, ColorYellow, len(report.PreSubmissionFailures), ColorReset)
		table := tablewriter.NewWriter(os.Stdout)
		table.SetHeader([]string{"#", "Receptor", "Monto", "Estado", "Razón"})
		table.SetColumnAlignment([]int{tablewriter.ALIGN_RIGHT, tablewriter.ALIGN_LEFT, tablewriter.ALIGN_RIGHT, tablewriter.ALIGN_LEFT, tablewriter.ALIGN_LEFT})
		for idx, p := range report.PreSubmissionFailures {
			table.Append([]string{
				fmt.Sprintf("%d", idx+1),
				p.Recipient,
				fmt.Sprintf("%s %s", p.Amount, p.Asset.Code),
				p.Status,
				truncateString(p.FailureReason, 60),
			})
		}
		table.Render()
	}

	if len(report.PostSubmissionFailures) > 0 {
		fmt.Printf("\n%s%sDetalle de Fallos Post-Envío (en Lote) (%d):%s\n", ColorBold, ColorYellow, len(report.PostSubmissionFailures), ColorReset)
		table := tablewriter.NewWriter(os.Stdout)
		table.SetHeader([]string{"#", "Receptor", "Monto", "Tx Hash Lote", "Razón del Lote"})
		table.SetColumnAlignment([]int{tablewriter.ALIGN_RIGHT, tablewriter.ALIGN_LEFT, tablewriter.ALIGN_RIGHT, tablewriter.ALIGN_LEFT, tablewriter.ALIGN_LEFT})
		for idx, p := range report.PostSubmissionFailures {
			table.Append([]string{
				fmt.Sprintf("%d", idx+1),
				p.Recipient,
				fmt.Sprintf("%s %s", p.Amount, p.Asset.Code),
				p.BatchTxHash,
				truncateString(p.FailureReason, 60), // FailureReason here is often the batch error
			})
		}
		table.Render()
	}

	fmt.Printf("%s%s----------------------------------------------------%s\n\n", ColorBold, ColorBlue, ColorReset)
}

func formatPaymentStatus(status string) string {
	switch status {
	case "SUCCESSFUL":
		return fmt.Sprintf("%s%s%s", ColorGreen, status, ColorReset)
	case "FAILED_PRE_SUBMISSION", "FAILED_IN_BATCH", "SKIPPED_ZERO_AMOUNT", "SKIPPED_NO_TRUSTLINE":
		return fmt.Sprintf("%s%s%s", ColorRed, status, ColorReset)
	default:
		return status
	}
}


func formatProgramStatus(status string) string {
	switch status {
	case "COMPLETED_SUCCESSFULLY":
		return fmt.Sprintf("%s%s%s%s", ColorGreen, ColorBold, status, ColorReset)
	case "COMPLETED_WITH_ERRORS", "ALL_FAILED", "FAILED_PREFLIGHT_CHECK", "FAILED_PREFLIGHT_CHECK_INSUFFICIENT_REWARD_ASSET", "FAILED_PREFLIGHT_CHECK_INSUFFICIENT_NATIVE_ASSET", "NO_PAYMENTS_SUCCESSFUL", "ALL_SKIPPED_PRE_SUBMISSION":
		return fmt.Sprintf("%s%s%s%s", ColorRed, ColorBold, status, ColorReset)
	case "NO_PAYMENTS_TO_PROCESS", "COMPLETED":
		return fmt.Sprintf("%s%s%s", ColorYellow, status, ColorReset)
	default:
		return status
	}
}

func formatBatchStatus(status string) string {
	switch status {
	case "SUCCESS":
		return fmt.Sprintf("%s%s%s%s", ColorGreen, ColorBold, status, ColorReset)
	case "FAILED":
		return fmt.Sprintf("%s%s%s%s", ColorRed, ColorBold, status, ColorReset)
	case "TIMEOUT_NEEDS_VERIFICATION":
		return fmt.Sprintf("%s%s%s%s", ColorYellow, ColorBold, status, ColorReset)
	default:
		return status
	}
}

func truncateString(s string, maxLen int) string {
	s = strings.ReplaceAll(s, "\n", " ") // Replace newlines to keep table clean
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// PrintConsolidatedSummary displays a summary of all program runs and burn operations.
func PrintConsolidatedSummary(appCtxInterface interface{}) {
	type appContextGetter interface {
		GetProgramRunSummaries() []models.ProgramExecutionSummary
		GetUnclaimedBurnSummaries() []models.BurnOperationSummary
		GetDailyBurnSummaries() []models.BurnOperationSummary
		GetNetwork() string // Assuming AppContext can provide network string
	}

	appCtx, ok := appCtxInterface.(appContextGetter)
	if !ok {
		fmt.Printf("%sError: No se pudo obtener el contexto de la aplicación para el resumen consolidado.%s\n", ColorRed, ColorReset)
		return
	}

	programRuns := appCtx.GetProgramRunSummaries()
	unclaimedBurns := appCtx.GetUnclaimedBurnSummaries()
	dailyBurns := appCtx.GetDailyBurnSummaries()
	networkName := appCtx.GetNetwork() // Renamed to avoid conflict if 'network' is used as a loop var

	fmt.Printf("\n%s%s--- RESUMEN CONSOLIDADO DE OPERACIONES ---%s\n", ColorBold, ColorBlue, ColorReset)
	totalProgramsExecuted := len(programRuns)
	totalUnclaimedBurns := len(unclaimedBurns)
	totalDailyBurns := len(dailyBurns)

	if totalProgramsExecuted == 0 && totalUnclaimedBurns == 0 && totalDailyBurns == 0 {
		fmt.Printf("%sNo hay operaciones para resumir en este período.%s\n", ColorYellow, ColorReset)
		fmt.Printf("%s%s----------------------------------------%s\n\n", ColorBold, ColorBlue, ColorReset)
		return
	}

	fmt.Printf("%sTotal de Ciclos de Programa Ejecutados:%s %d\n", ColorBold, ColorReset, totalProgramsExecuted)
	fmt.Printf("%sTotal de Quemas de Tokens No Reclamados:%s %d\n", ColorBold, ColorReset, totalUnclaimedBurns)
	fmt.Printf("%sTotal de Quemas Diarias de Tokens:%s %d\n", ColorBold, ColorReset, totalDailyBurns)

	if totalProgramsExecuted > 0 {
		fmt.Printf("\n%s%sResumen de Ejecuciones de Programas:%s\n", ColorBold, ColorCyan, ColorReset)
		table := tablewriter.NewWriter(os.Stdout)
		table.SetHeader([]string{"ID Programa", "Nombre", "Estado", "Distribuido", "Quemado (No Reclamado)", "Billeteras Pagadas"})
		table.SetColumnAlignment([]int{tablewriter.ALIGN_LEFT, tablewriter.ALIGN_LEFT, tablewriter.ALIGN_LEFT, tablewriter.ALIGN_RIGHT, tablewriter.ALIGN_RIGHT, tablewriter.ALIGN_RIGHT})
		totalDistributedAll := decimal.Zero
		totalBurnedAll := decimal.Zero

		for _, ps := range programRuns {
			dist, _ := decimal.NewFromString(ps.TotalAmountDistributed)
			totalDistributedAll = totalDistributedAll.Add(dist)
			
			burnedAmountStr := ps.UnclaimedTokensBurned
			if burnedAmountStr == "" {
				burnedAmountStr = "0"
			}
			burn, _ := decimal.NewFromString(burnedAmountStr)
			totalBurnedAll = totalBurnedAll.Add(burn)

			table.Append([]string{
				ps.ProgramID,
				truncateString(ps.ProgramName, 30),
				formatProgramStatus(ps.Status),
				fmt.Sprintf("%s %s", ps.TotalAmountDistributed, ps.RewardAsset.Code),
				fmt.Sprintf("%s %s", burnedAmountStr, ps.RewardAsset.Code), // Assuming burn asset is same as reward asset
				fmt.Sprintf("%d", ps.UniqueWalletsPaid),
			})
		}
		table.SetFooter([]string{"TOTALES", "", "", totalDistributedAll.StringFixed(7) + " XSHIB*", totalBurnedAll.StringFixed(7) + " XSHIB*", ""})
		table.SetFooterAlignment(tablewriter.ALIGN_RIGHT)
		table.Render()
		fmt.Printf("%s* Suma de XSHIB, asumiendo que todos los programas usan XSHIB como activo de recompensa/quema.%s\n", ColorFaint, ColorReset)
	}

	if totalUnclaimedBurns > 0 {
		fmt.Printf("\n%s%sResumen de Quemas de Tokens No Reclamados:%s\n", ColorBold, ColorCyan, ColorReset)
		table := tablewriter.NewWriter(os.Stdout)
		table.SetHeader([]string{"Asset", "Monto Quemado", "Estado", "Tx ID / Enlace", "Timestamp"})
		totalUnclaimedBurnedAmount := decimal.Zero
		var firstAsset models.Asset

		for _, bs := range unclaimedBurns {
			if bs.Status == "SUCCESSFUL" {
				amt, _ := decimal.NewFromString(bs.AmountBurned)
				totalUnclaimedBurnedAmount = totalUnclaimedBurnedAmount.Add(amt)
				if firstAsset.Code == "" { // Store the first asset for summary footer
					firstAsset = bs.Asset
				}
			}
			txInfo := truncateString(bs.TransactionID, 12)
			if bs.TransactionID != "" {
				txInfo = fmt.Sprintf("%s (%s)", truncateString(bs.TransactionID, 12), stellar.GetStellarExplorerLink(bs.TransactionID, networkName))
			}
			table.Append([]string{
				bs.Asset.Code,
				bs.AmountBurned,
				formatBurnStatus(bs.Status),
				txInfo,
				bs.Timestamp.Format(time.RFC822),
			})
		}
		if !totalUnclaimedBurnedAmount.IsZero() && firstAsset.Code != ""{
			table.SetFooter([]string{"TOTAL QUEMADO (Exitoso)", totalUnclaimedBurnedAmount.StringFixed(7) + " " + firstAsset.Code, "", "", ""})
		}
		table.Render()
	}
	
	if totalDailyBurns > 0 {
		fmt.Printf("\n%s%sResumen de Quemas Diarias de Tokens:%s\n", ColorBold, ColorCyan, ColorReset)
		table := tablewriter.NewWriter(os.Stdout)
		table.SetHeader([]string{"Asset", "Monto Quemado", "Estado", "Tx ID / Enlace", "Timestamp"})
		totalDailyBurnedAmount := decimal.Zero
		var firstAssetDaily models.Asset

		for _, bs := range dailyBurns {
			if bs.Status == "SUCCESSFUL" {
				amt, _ := decimal.NewFromString(bs.AmountBurned)
				totalDailyBurnedAmount = totalDailyBurnedAmount.Add(amt)
				if firstAssetDaily.Code == "" {
					firstAssetDaily = bs.Asset
				}
			}
			txInfo := truncateString(bs.TransactionID, 12)
			if bs.TransactionID != "" {
				txInfo = fmt.Sprintf("%s (%s)", truncateString(bs.TransactionID, 12), stellar.GetStellarExplorerLink(bs.TransactionID, networkName))
			}
			table.Append([]string{
				bs.Asset.Code,
				bs.AmountBurned,
				formatBurnStatus(bs.Status),
				txInfo,
				bs.Timestamp.Format(time.RFC822),
			})
		}
		if !totalDailyBurnedAmount.IsZero() && firstAssetDaily.Code != "" {
			table.SetFooter([]string{"TOTAL QUEMADO (Exitoso)", totalDailyBurnedAmount.StringFixed(7) + " " + firstAssetDaily.Code, "", "", ""})
		}
		table.Render()
	}

	fmt.Printf("%s%s----------------------------------------%s\n\n", ColorBold, ColorBlue, ColorReset)
}

func formatBurnStatus(status string) string {
	switch status {
	case "SUCCESSFUL":
		return fmt.Sprintf("%s%s%s", ColorGreen, status, ColorReset)
	case "FAILED_TRANSACTION", "FAILED_CALCULATION_PARSE", "FAILED_DISTRIBUTED_PARSE", "FAILED_INVALID_AMOUNT_CONFIG":
		return fmt.Sprintf("%s%s%s", ColorRed, status, ColorReset)
	case "SKIPPED_ASSET_MISMATCH", "NO_TOKENS_TO_BURN", "SKIPPED_DISABLED", "SKIPPED_ZERO_AMOUNT":
		return fmt.Sprintf("%s%s%s", ColorYellow, status, ColorReset)
	default:
		if status == "" {
			return fmt.Sprintf("%s%s%s", ColorFaint, "N/A", ColorReset)
		}
		return status
	}
}
