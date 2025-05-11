// payout_executor.go - Implementación del ejecutor de pagos de recompensas
package rewards

import (
	"errors"
	"fmt"
	"strconv"
	"strings" // Import the strings package
	"time"

	"github.com/munay/xshib-rewards-system/config"
	"github.com/munay/xshib-rewards-system/models"
	"github.com/munay/xshib-rewards-system/stellar" // Importa el paquete stellar local
	"github.com/shopspring/decimal"
	"github.com/sirupsen/logrus"
	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/txnbuild"
)

const stellarOpsPerTxLimit = 100 // Límite de operaciones por transacción en Stellar
const maxRetriesPerBatch = 3
const retryDelayBetweenAttempts = 5 * time.Second // Para reintentos dentro de un lote
const pauseBetweenBatches = 2 * time.Second       // Pausa entre envíos de lotes exitosos

// PayoutExecutor maneja la ejecución de pagos de recompensas
type PayoutExecutor struct {
	cfg                    *config.Config
	horizonClient          func() *horizonclient.Client
	payoutsCache           *models.PayoutsCache
	lastTxHashes           []string // Stores hashes of successfully submitted transactions
	TotalAmountDistributed decimal.Decimal
	PaidWallets            map[string]bool

	// Detailed tracking for the summary report
	processedBatches       []models.TransactionBatchSummary
	preSubmissionFailures  []models.PaymentDetail
	postSubmissionFailures []models.PaymentDetail // Payouts that failed as part of a batch, or specific ops in a successful batch
}

// NewPayoutExecutor crea una nueva instancia del ejecutor de pagos
func NewPayoutExecutor(horizonClientGetter func() *horizonclient.Client, payoutsCache *models.PayoutsCache) *PayoutExecutor {
	return &PayoutExecutor{
		horizonClient:          horizonClientGetter,
		payoutsCache:           payoutsCache,
		lastTxHashes:           make([]string, 0),
		TotalAmountDistributed: decimal.Zero,
		PaidWallets:            make(map[string]bool),
		processedBatches:       make([]models.TransactionBatchSummary, 0),
		preSubmissionFailures:  make([]models.PaymentDetail, 0),
		postSubmissionFailures: make([]models.PaymentDetail, 0),
	}
}

// ExecutePayouts ejecuta los pagos de recompensas para un programa específico
// y devuelve un informe final de la ejecución.
func (p *PayoutExecutor) ExecutePayouts(appCtxInterface interface{}, cfg *config.Config, program models.RewardProgram) (models.FinalReport, error) {
	startTime := time.Now()
	p.cfg = cfg // Store cfg for later use in helper methods if needed

	finalReport := models.FinalReport{
		ProgramSummary: models.ProgramExecutionSummary{
			ProgramID:          program.ProgramID,
			ProgramName:        program.ProjectName, // Use ProjectName
			RewardAsset:        program.RewardAsset,
			Criteria:           constructCriteriaString(program),
			ExecutionStartTime: startTime,
		},
		TransactionBatches:     make([]models.TransactionBatchSummary, 0),
		PreSubmissionFailures:  make([]models.PaymentDetail, 0),
		PostSubmissionFailures: make([]models.PaymentDetail, 0),
	}

	logrus.WithField("program", program.ProgramID).Info("Iniciando ejecución de pagos de recompensas por lotes")

	// Reset internal state for this execution run
	p.TotalAmountDistributed = decimal.Zero
	p.PaidWallets = make(map[string]bool)
	p.processedBatches = make([]models.TransactionBatchSummary, 0)
	p.preSubmissionFailures = make([]models.PaymentDetail, 0)
	p.postSubmissionFailures = make([]models.PaymentDetail, 0)
	p.lastTxHashes = make([]string, 0)

	allRewardsInCache := p.payoutsCache.GetRewards(program.ProgramID)
	// rewardsToProcess should be a slice of pointers
	rewardsToProcess := make([]*models.CalculatedPayout, 0, len(allRewardsInCache))
	for _, r := range allRewardsInCache {
		if !r.Paid {
			// r is already a *models.CalculatedPayout, so append directly
			rewardsToProcess = append(rewardsToProcess, r)
		}
	}

	if len(rewardsToProcess) == 0 {
		logrus.WithField("program", program.ProgramID).Info("No hay recompensas pendientes para pagar")
		finalReport.ProgramSummary.Status = "NO_PAYMENTS_TO_PROCESS"
		finalReport.ProgramSummary.ExecutionEndTime = time.Now()
		return finalReport, nil
	}

	logrus.WithFields(logrus.Fields{
		"program":                program.ProgramID,
		"dist_acct":              program.DistributionAccountPublicKey[:12] + "...",
		"num_rewards_to_process": len(rewardsToProcess),
	}).Info("Recompensas pendientes obtenidas, iniciando pre-chequeo de balance.")

	// --- Inicio Pre-flight Balance Check ---
	totalRequiredRewardAmount := 0.0
	for _, payout := range rewardsToProcess { // payout is *models.CalculatedPayout
		amount, err := strconv.ParseFloat(payout.Amount, 64)
		if err != nil {
			logrus.WithFields(logrus.Fields{
				"program": program.ProgramID, "account": payout.Account, "amount": payout.Amount, "error": err,
			}).Error("Error al parsear monto durante pre-chequeo, excluyendo del total.")
			continue
		}
		totalRequiredRewardAmount += amount
	}

	estimatedFeeXLM := float64(len(rewardsToProcess)) * 0.00001
	numExpectedTransactions := (len(rewardsToProcess) + stellarOpsPerTxLimit - 1) / stellarOpsPerTxLimit

	rewardAssetBalanceStr, errReward := p.FetchDistributionAccountBalance(cfg, program.DistributionAccountPublicKey, program.RewardAsset)
	nativeBalanceStr, errNative := p.FetchDistributionAccountBalance(cfg, program.DistributionAccountPublicKey, models.Asset{Code: "XLM", Issuer: ""})

	if errReward != nil || errNative != nil {
		errMsg := fmt.Sprintf("fallo al obtener balance para pre-chequeo: reward_err=%v, native_err=%v", errReward, errNative)
		logrus.WithFields(logrus.Fields{
			"program": program.ProgramID, "reward_err": errReward, "native_err": errNative,
		}).Error("PRE-CHECK FALLIDO: No se pudo obtener el balance de la cuenta de distribución.")
		finalReport.ProgramSummary.Status = "FAILED_PREFLIGHT_CHECK"
		finalReport.ProgramSummary.ExecutionEndTime = time.Now()
		// finalReport.ProgramSummary.FailureReason = errMsg // Add if FailureReason field is added to ProgramSummary
		return finalReport, errors.New(errMsg)
	}

	rewardAssetBalance, _ := strconv.ParseFloat(rewardAssetBalanceStr, 64)
	nativeBalance, _ := strconv.ParseFloat(nativeBalanceStr, 64)

	logrus.WithFields(logrus.Fields{
		"program":           program.ProgramID,
		"required_reward":   fmt.Sprintf("%.7f %s", totalRequiredRewardAmount, program.RewardAsset.Code),
		"available_reward":  fmt.Sprintf("%.7f %s", rewardAssetBalance, program.RewardAsset.Code),
		"required_xlm_fees": fmt.Sprintf("%.7f XLM (for %d ops in ~%d txns)", estimatedFeeXLM, len(rewardsToProcess), numExpectedTransactions),
		"available_xlm":     fmt.Sprintf("%.7f XLM", nativeBalance),
	}).Info("Resultado del Pre-chequeo de balance")

	if rewardAssetBalance < totalRequiredRewardAmount {
		logrus.WithFields(logrus.Fields{
			"program": program.ProgramID, "required_reward": totalRequiredRewardAmount, "available_reward": rewardAssetBalance, "asset": program.RewardAsset.Code,
		}).Error("PRE-CHECK FALLIDO: Fondos insuficientes del activo de recompensa.")
		errMsg := fmt.Sprintf("fondos insuficientes del activo de recompensa (%s): requerido %.7f, disponible %.7f", program.RewardAsset.Code, totalRequiredRewardAmount, rewardAssetBalance)
		finalReport.ProgramSummary.Status = "FAILED_PREFLIGHT_CHECK_INSUFFICIENT_REWARD_ASSET"
		finalReport.ProgramSummary.ExecutionEndTime = time.Now()
		return finalReport, errors.New(errMsg)
	}
	if nativeBalance < estimatedFeeXLM {
		logrus.WithFields(logrus.Fields{
			"program": program.ProgramID, "required_fees": estimatedFeeXLM, "available_native": nativeBalance,
		}).Error("PRE-CHECK FALLIDO: Fondos insuficientes de XLM para cubrir tasas estimadas.")
		errMsg := fmt.Sprintf("fondos insuficientes de XLM para tasas: requerido %.7f, disponible %.7f", estimatedFeeXLM, nativeBalance)
		finalReport.ProgramSummary.Status = "FAILED_PREFLIGHT_CHECK_INSUFFICIENT_NATIVE_ASSET"
		finalReport.ProgramSummary.ExecutionEndTime = time.Now()
		return finalReport, errors.New(errMsg)
	}
	logrus.WithField("program", program.ProgramID).Info("PRE-CHECK OK: Fondos suficientes detectados.")
	// --- Fin Pre-flight Balance Check ---

	operationsBatch := make([]txnbuild.Operation, 0, stellarOpsPerTxLimit)
	// payoutsInCurrentBatch should also be a slice of pointers
	payoutsInCurrentBatch := make([]*models.CalculatedPayout, 0, stellarOpsPerTxLimit)

	for i, payout := range rewardsToProcess { // payout is *models.CalculatedPayout
		paymentAmountDecimal, err := decimal.NewFromString(payout.Amount)
		if err != nil {
			logrus.WithFields(logrus.Fields{
				"program": program.ProgramID, "account": payout.Account, "amount": payout.Amount, "error": err,
			}).Error("Error al parsear monto para la operación de pago, añadiendo a pre-submission fallidos.")
			p.preSubmissionFailures = append(p.preSubmissionFailures, models.PaymentDetail{
				Recipient:     payout.Account,
				Amount:        payout.Amount,
				Asset:         program.RewardAsset,
				Status:        "FAILED_PRE_SUBMISSION",
				FailureReason: "Amount parsing error: " + err.Error(),
				Timestamp:     time.Now(),
			})
			continue
		}

		// Verificar si el monto del pago es mayor que cero antes de crear la operación
		if paymentAmountDecimal.LessThanOrEqual(decimal.Zero) {
			logrus.WithFields(logrus.Fields{
				"program":       program.ProgramID,
				"account":       payout.Account,
				"amount":        payout.Amount,
				"parsed_amount": paymentAmountDecimal.String(),
			}).Warn("Monto de pago es cero o menor, omitiendo esta operación de pago.")
			p.preSubmissionFailures = append(p.preSubmissionFailures, models.PaymentDetail{
				Recipient:     payout.Account,
				Amount:        payout.Amount,
				Asset:         program.RewardAsset,
				Status:        "SKIPPED_ZERO_AMOUNT",
				FailureReason: "Payment amount is zero or negative",
				Timestamp:     time.Now(),
			})
			continue // Saltar a la siguiente recompensa
		}

		// --- Verificación de Trustline para el activo de RECOMPENSA ahora se hace en la fase de CÁLCULO (rewards/calculator.go) ---
		// La lista rewardsToProcess que llega a ExecutePayouts ya debería haber sido filtrada por el Calculator
		// para incluir solo aquellos participantes que pueden recibir el RewardAsset.
		// Por lo tanto, el bloque p.checkTrustline(...) que estaba aquí ha sido eliminado.

		op := txnbuild.Payment{
			Destination: payout.Account,
			Asset:       program.RewardAsset.ToAsset(),
			Amount:      paymentAmountDecimal.StringFixed(7), // Use decimal for amount
		}
		operationsBatch = append(operationsBatch, &op)
		payoutsInCurrentBatch = append(payoutsInCurrentBatch, payout) // payout is already a pointer

		// Procesar el lote si está lleno o es el último pago
		if len(operationsBatch) > 0 && (len(operationsBatch) == stellarOpsPerTxLimit || i == len(rewardsToProcess)-1) {
			logrus.WithFields(logrus.Fields{
				"program":              program.ProgramID,
				"batch_size":           len(operationsBatch),
				"num_payouts_in_batch": len(payoutsInCurrentBatch),
			}).Info("Procesando lote de pagos.")

			var batchErr error
			batchSuccessful := false

			for attempt := 0; attempt < maxRetriesPerBatch; attempt++ {
				batchErr = stellar.SendTransaction(
					p.horizonClient(),
					program.DistributionAccountSecretKey,
					operationsBatch,
					program.Memo,
				)

				if batchErr == nil {
					batchSuccessful = true
					txHash := stellar.GetLastTransactionHash()
					if txHash != "" {
						p.lastTxHashes = append(p.lastTxHashes, txHash)
						if len(p.lastTxHashes) > 10 {
							p.lastTxHashes = p.lastTxHashes[len(p.lastTxHashes)-10:]
						}
						explorerLink := stellar.GetStellarExplorerLink(txHash, cfg.Network)
						logrus.WithFields(logrus.Fields{
							"program": program.ProgramID, "batch_size": len(operationsBatch), "tx_hash": txHash, "explorer_link": explorerLink,
						}).Info("Lote de pagos enviado exitosamente.")
						fmt.Printf("  %s↳ Lote Éxito!%s Transacción: %s%s%s (%d ops)\n", "\u001B[32m", "\u001B[0m", "\u001B[36m", explorerLink, "\u001B[0m", len(operationsBatch))
					} else {
						logrus.WithFields(logrus.Fields{
							"program": program.ProgramID, "batch_size": len(operationsBatch),
						}).Warn("Lote de pagos enviado, pero no se pudo obtener el hash de la transacción.")
					}
					break
				}

				var herr *horizonclient.Error
				isTerminalError := false
				if errors.As(batchErr, &herr) {
					logFields := logrus.Fields{
						"program":    program.ProgramID,
						"batch_size": len(operationsBatch),
						"error":      batchErr.Error(),
						"title":      herr.Problem.Title,
						"status":     herr.Problem.Status,
						"detail":     herr.Problem.Detail,
						"attempt":    attempt + 1,
					}
					if herr.Problem.Extras != nil {
						if txHash, ok := herr.Problem.Extras["hash"]; ok {
							logFields["tx_hash_on_error"] = txHash
						}
						if envelopeXDR, ok := herr.Problem.Extras["envelope_xdr"]; ok {
							logFields["envelope_xdr_on_error"] = envelopeXDR // Potentially large, but useful for debugging
						}
					}
					logrus.WithFields(logFields).Warn("Error de Horizon al enviar lote de pagos.")

					if herr.Problem.Title == "Transaction Submission Timeout" {
						logrus.WithFields(logFields).Error("TIMEOUT DE SUBMISIÓN DE TRANSACCIÓN. Por favor, verifique manualmente el estado de la transacción en el explorador usando el hash si está disponible en los logs ('tx_hash_on_error'). La transacción podría haberse procesado a pesar del timeout.")
						// For timeouts, we might not want to immediately mark as terminal,
						// as the transaction *could* still succeed. However, for batch processing,
						// retrying the same batch after a timeout is risky (double spend).
						// For now, we'll let it be handled by the existing terminal error logic or max retries.
					}

					if herr.Problem.Extras != nil {
						if resultCodesVal, ok := herr.Problem.Extras["result_codes"]; ok && resultCodesVal != nil {
							logrus.WithFields(logFields).WithField("result_codes", resultCodesVal).Error("Error de transacción de Horizon (con result_codes), marcando como terminal para el lote.")
							isTerminalError = true // Mark as terminal if result_codes are present

							// Attempt to parse operation results for detailed logging
							if opResults, ok := resultCodesVal.(map[string]interface{}); ok {
								if ops, ok := opResults["operations"].([]interface{}); ok {
									for opIdx, opRes := range ops {
										if opResStr, ok := opRes.(string); ok {
											if opResStr != "op_success" {
												failedOpLogFields := logrus.Fields{
													"program_id":      program.ProgramID,
													"batch_op_index":  opIdx,
													"operation_error": opResStr,
												}
												if opIdx < len(payoutsInCurrentBatch) {
													failedPayout := payoutsInCurrentBatch[opIdx]
													failedOpLogFields["recipient"] = failedPayout.Account
													failedOpLogFields["amount"] = failedPayout.Amount
												}
												logrus.WithFields(failedOpLogFields).Error("Operación fallida dentro del lote.")
											}
										}
									}
								}
							}
						}
					}
					// Check status code for terminal error if not already determined by result_codes
					if !isTerminalError && herr.Problem.Status >= 400 && herr.Problem.Status < 500 {
						logrus.WithField("status", herr.Problem.Status).Error("Error 4xx de Horizon, marcando como terminal para el lote.")
						isTerminalError = true
					}
				} else {
					logrus.WithFields(logrus.Fields{
						"program": program.ProgramID, "batch_size": len(operationsBatch), "error": batchErr.Error(), "attempt": attempt + 1,
					}).Warn("Error no-Horizon al enviar lote de pagos, reintentando...")
				}

				if isTerminalError {
					break
				}

				if attempt < maxRetriesPerBatch-1 {
					logrus.WithFields(logrus.Fields{
						"program": program.ProgramID, "batch_size": len(operationsBatch), "attempt": attempt + 1,
					}).Info("Esperando antes del siguiente intento para el lote...")
					time.Sleep(retryDelayBetweenAttempts)
				}
			}

			// --- Populate Batch Summary ---
			currentBatchTxHash := ""
			batchTimestamp := time.Now()
			var finalBatchErr error // To store the error after retries for the batch summary

			if batchSuccessful {
				currentBatchTxHash = stellar.GetLastTransactionHash() // Assuming this is reliable now
				if currentBatchTxHash == "" {
					logrus.Warn("Successful batch but no transaction hash retrieved.")
				}
			} else if herr, ok := batchErr.(*horizonclient.Error); ok && herr.Problem.Extras != nil {
				// Try to get hash even from a failed/timeout transaction
				if txHashVal, okHash := herr.Problem.Extras["hash"]; okHash {
					if txHashStr, okStr := txHashVal.(string); okStr {
						currentBatchTxHash = txHashStr
					}
				}
			}
			finalBatchErr = batchErr // Store the last error for the batch

			batchSummary := models.TransactionBatchSummary{
				TransactionID:     currentBatchTxHash,
				Timestamp:         batchTimestamp,
				ExplorerLink:      stellar.GetStellarExplorerLink(currentBatchTxHash, cfg.Network), // cfg is p.cfg
				PaymentsAttempted: make([]models.PaymentDetail, 0, len(payoutsInCurrentBatch)),
			}
			if finalBatchErr != nil {
				batchSummary.RawError = finalBatchErr.Error()
			}

			if batchSuccessful {
				batchSummary.BatchStatus = "SUCCESS"
				for _, successfulPayout := range payoutsInCurrentBatch {
					parsedAmountDecimal, _ := decimal.NewFromString(successfulPayout.Amount) // Should not fail if pre-check passed
					p.TotalAmountDistributed = p.TotalAmountDistributed.Add(parsedAmountDecimal)
					p.PaidWallets[successfulPayout.Account] = true
					p.payoutsCache.MarkAsPaid(program.ProgramID, successfulPayout.Account)

					batchSummary.PaymentsAttempted = append(batchSummary.PaymentsAttempted, models.PaymentDetail{
						Recipient:   successfulPayout.Account,
						Amount:      successfulPayout.Amount,
						Asset:       program.RewardAsset,
						Status:      "SUCCESSFUL",
						Timestamp:   batchTimestamp,
						BatchTxHash: currentBatchTxHash,
					})
				}
			} else {
				logrus.WithFields(logrus.Fields{
					"program": program.ProgramID, "batch_size": len(operationsBatch), "error": finalBatchErr.Error(),
				}).Error("FALLO PERSISTENTE DEL LOTE: El lote de pagos falló después de todos los reintentos.")

				batchStatus := "FAILED"
				if herr, ok := finalBatchErr.(*horizonclient.Error); ok && herr.Problem.Title == "Transaction Submission Timeout" {
					batchStatus = "TIMEOUT_NEEDS_VERIFICATION"
				}
				batchSummary.BatchStatus = batchStatus

				for _, payoutInFailedBatch := range payoutsInCurrentBatch {
					paymentDetail := models.PaymentDetail{
						Recipient:     payoutInFailedBatch.Account,
						Amount:        payoutInFailedBatch.Amount,
						Asset:         program.RewardAsset,
						Status:        "FAILED_IN_BATCH", // Or more specific if op results are parsed
						FailureReason: finalBatchErr.Error(),
						Timestamp:     batchTimestamp,
						BatchTxHash:   currentBatchTxHash,
					}
					p.postSubmissionFailures = append(p.postSubmissionFailures, paymentDetail)
					batchSummary.PaymentsAttempted = append(batchSummary.PaymentsAttempted, paymentDetail)
				}
			}
			p.processedBatches = append(p.processedBatches, batchSummary)
			// --- End Populate Batch Summary ---

			operationsBatch = make([]txnbuild.Operation, 0, stellarOpsPerTxLimit)
			payoutsInCurrentBatch = make([]*models.CalculatedPayout, 0, stellarOpsPerTxLimit) // Reset with pointer type

			if i < len(rewardsToProcess)-1 && len(rewardsToProcess) > stellarOpsPerTxLimit {
				logrus.Infof("Pausa de %v antes del siguiente lote...", pauseBetweenBatches)
				time.Sleep(pauseBetweenBatches)
			}
		}
	}

	// --- Final Report Assembly ---
	finalReport.ProgramSummary.ExecutionEndTime = time.Now()
	finalReport.ProgramSummary.TotalAmountDistributed = p.TotalAmountDistributed.StringFixed(7)
	finalReport.ProgramSummary.UniqueWalletsPaid = len(p.PaidWallets)

	// Calculate total amount from rewardsToProcess for TotalAmountCalculated
	totalCalculatedDecimal := decimal.Zero
	for _, r := range rewardsToProcess { // rewardsToProcess contains all initially valid payouts
		amt, err := decimal.NewFromString(r.Amount)
		if err == nil { // Should not error if initial parsing was okay
			totalCalculatedDecimal = totalCalculatedDecimal.Add(amt)
		}
	}
	finalReport.ProgramSummary.TotalAmountCalculated = totalCalculatedDecimal.StringFixed(7)
	finalReport.ProgramSummary.TotalPaymentsAttempted = len(rewardsToProcess)

	totalSuccessful := 0
	for _, batch := range p.processedBatches {
		for _, payment := range batch.PaymentsAttempted {
			if payment.Status == "SUCCESSFUL" {
				totalSuccessful++
			}
		}
	}
	finalReport.ProgramSummary.TotalPaymentsSuccessful = totalSuccessful
	finalReport.ProgramSummary.TotalPaymentsFailed = len(p.preSubmissionFailures) + len(p.postSubmissionFailures)

	if finalReport.ProgramSummary.TotalPaymentsFailed > 0 && totalSuccessful > 0 {
		finalReport.ProgramSummary.Status = "COMPLETED_WITH_ERRORS"
	} else if finalReport.ProgramSummary.TotalPaymentsFailed > 0 && totalSuccessful == 0 { // All failed
		finalReport.ProgramSummary.Status = "ALL_FAILED"
	} else if totalSuccessful == 0 && len(rewardsToProcess) > 0 && len(p.preSubmissionFailures) == len(rewardsToProcess) {
		finalReport.ProgramSummary.Status = "ALL_SKIPPED_PRE_SUBMISSION"
	} else if totalSuccessful == 0 && len(rewardsToProcess) > 0 {
		finalReport.ProgramSummary.Status = "NO_PAYMENTS_SUCCESSFUL" // General catch-all if not covered above
	} else if totalSuccessful == len(rewardsToProcess) && totalSuccessful > 0 { // All successful
		finalReport.ProgramSummary.Status = "COMPLETED_SUCCESSFULLY"
	} else if len(rewardsToProcess) == 0 { // Already handled, but for completeness
		finalReport.ProgramSummary.Status = "NO_PAYMENTS_TO_PROCESS"
	} else {
		finalReport.ProgramSummary.Status = "COMPLETED" // Default if other specific statuses don't match
	}

	finalReport.TransactionBatches = p.processedBatches
	finalReport.PreSubmissionFailures = p.preSubmissionFailures
	finalReport.PostSubmissionFailures = p.postSubmissionFailures

	// --- Burn Unclaimed Tokens ---
	if cfg.BurnConfig.BurnUnclaimedTokens.Enabled {
		// Pass appCtxInterface to executeUnclaimedTokenBurn
		burnReport, err := p.executeUnclaimedTokenBurn(appCtxInterface, cfg, program, &finalReport.ProgramSummary)
		if err != nil {
			logrus.WithError(err).WithField("program_id", program.ProgramID).Error("Error executing unclaimed token burn")
			// Optionally, update finalReport status or add a note about burn failure
		}
		if burnReport != nil {
			finalReport.ProgramSummary.UnclaimedTokensBurned = burnReport.AmountBurned
			finalReport.ProgramSummary.BurnTransactionID = burnReport.TransactionID
			finalReport.ProgramSummary.BurnStatus = burnReport.Status
			finalReport.ProgramSummary.BurnFailureReason = burnReport.FailureReason
		}
	}
	// --- End Burn Unclaimed Tokens ---

	// --- End Final Report Assembly ---

	logrus.WithFields(logrus.Fields{
		"program":               program.ProgramID,
		"status":                finalReport.ProgramSummary.Status,
		"total_distributed":     finalReport.ProgramSummary.TotalAmountDistributed,
		"unique_wallets_paid":   finalReport.ProgramSummary.UniqueWalletsPaid,
		"successful_payments":   finalReport.ProgramSummary.TotalPaymentsSuccessful,
		"failed_payments":       finalReport.ProgramSummary.TotalPaymentsFailed,
		"pre_submission_fails":  len(finalReport.PreSubmissionFailures),
		"post_submission_fails": len(finalReport.PostSubmissionFailures),
		"tx_hashes_recorded":    len(p.lastTxHashes),
	}).Info("Ejecución de pagos por lotes completada.")
	return finalReport, nil
}

// GetPayoutSummary devuelve el total distribuido y el número de wallets únicas pagadas.
// DEPRECATED: Use FinalReport from ExecutePayouts.
func (p *PayoutExecutor) GetPayoutSummary() (totalDistributed float64, uniqueWalletsPaid int) {
	val, _ := p.TotalAmountDistributed.Float64()
	return val, len(p.PaidWallets)
}

// GetFailedPayouts devuelve la lista de pagos que fallaron persistentemente en la última ejecución.
// DEPRECATED: Use FinalReport from ExecutePayouts for detailed pre and post submission failures.
// This function now returns an empty slice as its original purpose is covered by FinalReport.
func (p *PayoutExecutor) GetFailedPayouts() []*models.CalculatedPayout {
	logrus.Warn("GetFailedPayouts is deprecated. Use FinalReport for failure details.")
	return make([]*models.CalculatedPayout, 0)
}

// constructCriteriaString safely creates a criteria string for the report.
func constructCriteriaString(program models.RewardProgram) string {
	targetAssetCode := "N/A"
	if program.TargetAsset != nil {
		targetAssetCode = program.TargetAsset.Code
	}
	// Add more details based on program type if needed
	if program.Type == "liquidity_pool" {
		poolInfo := "N/A"
		if program.LiquidityProgram.PoolID != "" {
			poolInfo = program.LiquidityProgram.PoolID
		} else if len(program.LiquidityProgram.PoolAssets) > 0 {
			assetStrings := []string{}
			for _, pa := range program.LiquidityProgram.PoolAssets {
				assetStrings = append(assetStrings, pa.Code)
			}
			poolInfo = fmt.Sprintf("Assets: %s", strings.Join(assetStrings, "/"))
		}
		return fmt.Sprintf("Type: %s, Pool: %s", program.Type, poolInfo)
	}
	return fmt.Sprintf("Type: %s, Target Asset: %s", program.Type, targetAssetCode)
}

// FetchDistributionAccountBalance obtiene el saldo del activo de recompensa para la cuenta de distribución.
func (p *PayoutExecutor) FetchDistributionAccountBalance(cfg *config.Config, accountID string, asset models.Asset) (string, error) {
	logrus.WithFields(logrus.Fields{"account_id": accountID, "asset_code": asset.Code, "asset_issuer": asset.Issuer}).Debug("Fetching distribution account balance")
	client := p.horizonClient()
	if client == nil {
		return "Error", fmt.Errorf("horizon client no inicializado")
	}
	accountRequest := horizonclient.AccountRequest{AccountID: accountID}
	accountDetails, err := client.AccountDetail(accountRequest)
	if err != nil {
		logrus.WithError(err).WithField("account_id", accountID).Error("Error fetching account details for balance")
		var herr *horizonclient.Error
		if errors.As(err, &herr) {
			return "Error", fmt.Errorf("error Horizon al obtener detalles de cuenta %s (status %d): %s", accountID, herr.Problem.Status, herr.Problem.Title)
		}
		return "Error", fmt.Errorf("error al obtener detalles de la cuenta %s: %w", accountID, err)
	}

	for _, balance := range accountDetails.Balances {
		isNativeAsset := asset.Issuer == "" && asset.Code == "XLM"
		if isNativeAsset {
			if balance.Asset.Type == "native" {
				return balance.Balance, nil
			}
		} else {
			if balance.Asset.Type != "native" && balance.Asset.Code == asset.Code && balance.Asset.Issuer == asset.Issuer {
				return balance.Balance, nil
			}
		}
	}
	logrus.WithFields(logrus.Fields{"account_id": accountID, "asset_code": asset.Code, "asset_issuer": asset.Issuer}).Warn("Asset not found in account balances")
	return "0.0000000", nil // Consider returning an error or specific value if asset not found?
}

// checkTrustline verifica si una cuenta tiene una línea de confianza para un activo específico.
func (p *PayoutExecutor) checkTrustline(cfg *config.Config, accountID string, asset models.Asset) (bool, error) {
	// No se necesita verificar trustline para XLM nativo
	if asset.Issuer == "" && asset.Code == "XLM" {
		return true, nil
	}

	client := p.horizonClient()
	if client == nil {
		return false, fmt.Errorf("horizon client no inicializado para checkTrustline")
	}
	accountRequest := horizonclient.AccountRequest{AccountID: accountID}
	accountDetails, err := client.AccountDetail(accountRequest)
	if err != nil {
		// Manejar error específico de cuenta no encontrada
		var herr *horizonclient.Error
		if errors.As(err, &herr) && herr.Problem.Status == 404 {
			logrus.WithField("account_id", accountID).Warn("checkTrustline: Cuenta no encontrada en Horizon.")
			return false, nil // Cuenta no existe, por lo tanto no tiene trustline (y fallaría con op_no_destination)
		}
		logrus.WithError(err).WithField("account_id", accountID).Error("checkTrustline: Error fetching account details")
		return false, fmt.Errorf("error al obtener detalles de cuenta %s para checkTrustline: %w", accountID, err)
	}

	for _, balance := range accountDetails.Balances {
		if balance.Asset.Type != "native" && balance.Asset.Code == asset.Code && balance.Asset.Issuer == asset.Issuer {
			// Trustline encontrada
			return true, nil
		}
	}

	// Trustline no encontrada
	return false, nil
}

// GetLastTransactionHashes devuelve los últimos hashes de transacciones ejecutadas
func (p *PayoutExecutor) GetLastTransactionHashes() []string {
	hashesCopy := make([]string, len(p.lastTxHashes))
	copy(hashesCopy, p.lastTxHashes)
	return hashesCopy
}

// ClearLastTransactionHashes borra los hashes de transacciones almacenados.
func (p *PayoutExecutor) ClearLastTransactionHashes() {
	p.lastTxHashes = make([]string, 0)
	logrus.Debug("Hashes de transacciones anteriores borrados del ejecutor de pagos.")
}

// Helper function to import strings if not already imported (it should be by fmt)
// This is just to ensure the compiler is happy if strings.Join was the only usage.
// In Go, direct imports are preferred over indirect ones being relied upon.
// var _ = strings.Join // This is no longer needed as strings is directly imported

// PerformDailyBurn executes the configured daily token burn and returns a summary.
func (p *PayoutExecutor) PerformDailyBurn(cfg *config.Config) (*models.BurnOperationSummary, error) {
	dailyBurnCfg := cfg.BurnConfig.DailyBurn
	burnSummary := &models.BurnOperationSummary{
		Asset:     models.Asset{Code: dailyBurnCfg.AssetCode, Issuer: dailyBurnCfg.AssetIssuer},
		Timestamp: time.Now(),
		Memo:      dailyBurnCfg.Memo,
	}
	if burnSummary.Memo == "" {
		burnSummary.Memo = "Daily Token Burn"
	}
	if len(burnSummary.Memo) > 28 {
		burnSummary.Memo = burnSummary.Memo[:28]
	}


	if !dailyBurnCfg.Enabled {
		logrus.Warn("DAILY BURN: Skipped - Daily burn is not enabled in configuration.")
		burnSummary.Status = "SKIPPED_DISABLED"
		burnSummary.AmountBurned = "0"
		return burnSummary, nil
	}
	logrus.Info("DAILY BURN: Processing daily burn as it is enabled.")

	amountToBurn, err := decimal.NewFromString(dailyBurnCfg.AmountPerDay)
	if err != nil {
		logrus.WithError(err).WithField("amount_per_day", dailyBurnCfg.AmountPerDay).Error("DAILY BURN: Failed - Invalid amount_per_day for daily burn.")
		burnSummary.Status = "FAILED_INVALID_AMOUNT_CONFIG"
		burnSummary.FailureReason = "Invalid amount_per_day: " + err.Error()
		burnSummary.AmountBurned = "0"
		return burnSummary, fmt.Errorf("invalid amount_per_day for daily burn: %w", err)
	}
	burnSummary.AmountBurned = amountToBurn.StringFixed(7) // Store attempted amount

	if amountToBurn.LessThanOrEqual(decimal.Zero) {
		logrus.Warnf("DAILY BURN: Skipped - Configured amount_per_day (%s) is zero or negative.", dailyBurnCfg.AmountPerDay)
		burnSummary.Status = "SKIPPED_ZERO_AMOUNT"
		// AmountBurned is already set
		return burnSummary, nil
	}
	logrus.Infof("DAILY BURN: Amount to burn: %s %s", amountToBurn.StringFixed(7), dailyBurnCfg.AssetCode)

	var burnAsset txnbuild.Asset // Use the interface type
	if dailyBurnCfg.AssetCode == "XLM" && dailyBurnCfg.AssetIssuer == "" { // Native XLM
		burnAsset = txnbuild.NativeAsset{}
	} else {
		burnAsset = txnbuild.CreditAsset{Code: dailyBurnCfg.AssetCode, Issuer: dailyBurnCfg.AssetIssuer}
	}


	logrus.WithFields(logrus.Fields{
		"amount":        amountToBurn.StringFixed(7),
		"asset":         dailyBurnCfg.AssetCode,
		"issuer":        dailyBurnCfg.AssetIssuer,
		"burn_wallet":   cfg.BurnConfig.BurnWalletAddress,
		"source_wallet": dailyBurnCfg.DistributionAccountPublicKey,
	}).Info("Attempting daily token burn.")

	burnOp := txnbuild.Payment{
		Destination: cfg.BurnConfig.BurnWalletAddress,
		Asset:       burnAsset,
		Amount:      amountToBurn.StringFixed(7),
	}

	// Ensure horizonClient is available. The PayoutExecutor already has a horizonClient getter.
	// The SendTransaction function will use p.horizonClient()
	err = stellar.SendTransaction(
		p.horizonClient(), // Use the existing horizon client getter
		dailyBurnCfg.DistributionAccountSecretKey,
		[]txnbuild.Operation{&burnOp},
		burnSummary.Memo, // Use memo from summary (which was already prepared)
	)

	txHash := stellar.GetLastTransactionHash()
	explorerLink := stellar.GetStellarExplorerLink(txHash, cfg.Network)
	burnSummary.TransactionID = txHash
	burnSummary.ExplorerLink = explorerLink

	if err != nil {
		logrus.WithError(err).WithFields(logrus.Fields{
			"amount":   amountToBurn.StringFixed(7),
			"asset":    dailyBurnCfg.AssetCode,
			"tx_hash":  txHash,
			"explorer": explorerLink,
		}).Error("Failed to send daily burn transaction.")
		burnSummary.Status = "FAILED_TRANSACTION"
		var herr *horizonclient.Error
		if errors.As(err, &herr) {
			burnSummary.FailureReason = fmt.Sprintf("Horizon Error: %s (Status: %d, Detail: %s)", herr.Problem.Title, herr.Problem.Status, herr.Problem.Detail)
		} else {
			burnSummary.FailureReason = err.Error()
		}
		burnSummary.AmountBurned = "0.0000000" // Actual burned is 0 on failure
		return burnSummary, fmt.Errorf("failed to send daily burn transaction: %w", err)
	}

	logrus.WithFields(logrus.Fields{
		"amount":   amountToBurn.StringFixed(7),
		"asset":    dailyBurnCfg.AssetCode,
		"tx_hash":  txHash,
		"explorer": explorerLink,
	}).Info("Successfully performed daily token burn.")
	burnSummary.Status = "SUCCESSFUL"
	// AmountBurned is already set to the attempted (and successful) amount.
	return burnSummary, nil
}

// executeUnclaimedTokenBurn handles the logic for burning unclaimed tokens for a program.
// It now takes appCtx to add the burn summary.
func (p *PayoutExecutor) executeUnclaimedTokenBurn(appCtxInterface interface{}, cfg *config.Config, program models.RewardProgram, summary *models.ProgramExecutionSummary) (*models.BurnOperationSummary, error) {
	burnConfig := cfg.BurnConfig.BurnUnclaimedTokens
	burnSummary := &models.BurnOperationSummary{ // Initialize burnSummary to ensure it's not nil
		Asset:     models.Asset{Code: burnConfig.AssetCode, Issuer: burnConfig.AssetIssuer},
		Timestamp: time.Now(),
	}

	if !burnConfig.Enabled {
		logrus.Warnf("UNCLAIMED BURN (Program: %s): Skipped - Feature is not enabled in configuration.", program.ProgramID)
		// Return nil, nil as per original logic for disabled feature, so it doesn't affect ProgramSummary fields
		return nil, nil 
	}
	logrus.Infof("UNCLAIMED BURN (Program: %s): Processing as feature is enabled.", program.ProgramID)

	// Ensure appCtx is of the expected type to call AddUnclaimedBurnSummary
	type appContextInterface interface {
		AddUnclaimedBurnSummary(summary models.BurnOperationSummary)
	}
	appCtx, ok := appCtxInterface.(appContextInterface)
	if !ok {
		logrus.Error("executeUnclaimedTokenBurn: appCtxInterface does not implement AddUnclaimedBurnSummary")
		// Decide how to handle this: maybe return an error or just log
		// For now, we'll proceed without adding to summary if interface is wrong, but this indicates a setup issue.
	}

	if burnConfig.AssetCode != program.RewardAsset.Code || burnConfig.AssetIssuer != program.RewardAsset.Issuer {
		logrus.WithFields(logrus.Fields{
			"program_id":        program.ProgramID,
			"program_asset":     program.RewardAsset.Code + ":" + program.RewardAsset.Issuer,
			"burn_config_asset": burnConfig.AssetCode + ":" + burnConfig.AssetIssuer,
		}).Warnf("UNCLAIMED BURN (Program: %s): Skipped - Asset mismatch between program reward asset and burn configuration asset.", program.ProgramID)
		burnSummary.Status = "SKIPPED_ASSET_MISMATCH"
		if appCtx != nil {
			appCtx.AddUnclaimedBurnSummary(*burnSummary)
		}
		return burnSummary, nil
	}

	totalCalculated, err := decimal.NewFromString(summary.TotalAmountCalculated)
	if err != nil {
		logrus.WithError(err).WithField("program_id", program.ProgramID).Errorf("UNCLAIMED BURN (Program: %s): Failed - Could not parse TotalAmountCalculated for burn.", program.ProgramID)
		burnSummary.Status = "FAILED_CALCULATION_PARSE"
		burnSummary.FailureReason = "Error parsing TotalAmountCalculated: " + err.Error()
		if appCtx != nil {
			appCtx.AddUnclaimedBurnSummary(*burnSummary)
		}
		return burnSummary, err
	}
	totalDistributed, err := decimal.NewFromString(summary.TotalAmountDistributed)
	if err != nil {
		logrus.WithError(err).WithField("program_id", program.ProgramID).Errorf("UNCLAIMED BURN (Program: %s): Failed - Could not parse TotalAmountDistributed for burn.", program.ProgramID)
		burnSummary.Status = "FAILED_DISTRIBUTED_PARSE"
		burnSummary.FailureReason = "Error parsing TotalAmountDistributed: " + err.Error()
		if appCtx != nil {
			appCtx.AddUnclaimedBurnSummary(*burnSummary)
		}
		return burnSummary, err
	}

	unclaimedAmount := totalCalculated.Sub(totalDistributed)
	burnSummary.AmountBurned = unclaimedAmount.StringFixed(7) // Set attempted/actual burn amount

	if unclaimedAmount.LessThanOrEqual(decimal.Zero) {
		logrus.WithFields(logrus.Fields{
			"program_id":       program.ProgramID,
			"unclaimed_amount": unclaimedAmount.String(),
		}).Warnf("UNCLAIMED BURN (Program: %s): Skipped - No unclaimed tokens to burn or unclaimed amount is zero/negative.", program.ProgramID)
		burnSummary.Status = "NO_TOKENS_TO_BURN"
		// AmountBurned is already set (unclaimedAmount.StringFixed(7))
		if appCtx != nil {
			appCtx.AddUnclaimedBurnSummary(*burnSummary)
		}
		return burnSummary, nil
	}

	logrus.WithFields(logrus.Fields{
		"program_id":       program.ProgramID,
		"unclaimed_amount": unclaimedAmount.StringFixed(7),
		"burn_wallet":      cfg.BurnConfig.BurnWalletAddress,
		"asset_to_burn":    burnConfig.AssetCode,
	}).Infof("UNCLAIMED BURN (Program: %s): Attempting to burn unclaimed tokens.", program.ProgramID)

	burnOp := txnbuild.Payment{
		Destination: cfg.BurnConfig.BurnWalletAddress,
		Asset:       program.RewardAsset.ToAsset(), // Use program's reward asset which matches burnConfig asset
		Amount:      unclaimedAmount.StringFixed(7),
	}

	burnMemo := "Burn Unclaimed: " + program.ProgramID
	if len(burnMemo) > 28 { // Stellar memo length limit
		burnMemo = burnMemo[:28]
	}
	burnSummary.Memo = burnMemo

	err = stellar.SendTransaction(
		p.horizonClient(),
		program.DistributionAccountSecretKey, // Use the program's distribution account for the burn
		[]txnbuild.Operation{&burnOp},
		burnMemo,
	)

	burnTxHash := stellar.GetLastTransactionHash() // Get hash regardless of error, might be available on timeout
	explorerLink := stellar.GetStellarExplorerLink(burnTxHash, cfg.Network)

	if err != nil {
		logrus.WithError(err).WithFields(logrus.Fields{
			"program_id": program.ProgramID,
			"amount":     unclaimedAmount.StringFixed(7),
			"tx_hash":    burnTxHash,
		}).Error("Failed to send burn transaction for unclaimed tokens.")
		
		var herr *horizonclient.Error
		failureReason := err.Error()
		if errors.As(err, &herr) {
			failureReason = fmt.Sprintf("Horizon Error: %s (Status: %d, Detail: %s)", herr.Problem.Title, herr.Problem.Status, herr.Problem.Detail)
		}

		burnSummary.TransactionID = burnTxHash
		burnSummary.ExplorerLink = explorerLink
		burnSummary.AmountBurned = "0.0000000" // On failure, actual burned is 0
		burnSummary.Status = "FAILED_TRANSACTION"
		burnSummary.FailureReason = failureReason
		// Timestamp already set
		if appCtx != nil {
			appCtx.AddUnclaimedBurnSummary(*burnSummary)
		}
		return burnSummary, err
	}

	logrus.WithFields(logrus.Fields{
		"program_id": program.ProgramID,
		"amount":     unclaimedAmount.StringFixed(7),
		"tx_hash":    burnTxHash,
		"explorer":   explorerLink,
	}).Info("Successfully burned unclaimed tokens.")

	burnSummary.TransactionID = burnTxHash
	burnSummary.ExplorerLink = explorerLink
	burnSummary.AmountBurned = unclaimedAmount.StringFixed(7) // Successfully burned amount
	burnSummary.Status = "SUCCESSFUL"
	// Timestamp already set
	if appCtx != nil {
		appCtx.AddUnclaimedBurnSummary(*burnSummary)
	}
	return burnSummary, nil
}
