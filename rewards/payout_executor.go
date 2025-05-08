// payout_executor.go - Implementación del ejecutor de pagos de recompensas
package rewards

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/munay/xshib-rewards-system/config"
	"github.com/munay/xshib-rewards-system/models"
	"github.com/munay/xshib-rewards-system/stellar" // Importa el paquete stellar local
	"github.com/sirupsen/logrus"
	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/txnbuild"
)

const stellarOpsPerTxLimit = 100 // Límite de operaciones por transacción en Stellar
const maxRetriesPerBatch = 3
const retryDelayBetweenAttempts = 5 * time.Second // Para reintentos dentro de un lote
const pauseBetweenBatches = 2 * time.Second    // Pausa entre envíos de lotes exitosos

// PayoutExecutor maneja la ejecución de pagos de recompensas
type PayoutExecutor struct {
	cfg                    *config.Config
	horizonClient          func() *horizonclient.Client
	payoutsCache           *models.PayoutsCache
	lastTxHashes           []string
	TotalAmountDistributed float64
	PaidWallets            map[string]bool
	FailedPayouts          []*models.CalculatedPayout // Changed to slice of pointers
}

// NewPayoutExecutor crea una nueva instancia del ejecutor de pagos
func NewPayoutExecutor(cfg *config.Config, horizonClientGetter func() *horizonclient.Client, payoutsCache *models.PayoutsCache) *PayoutExecutor {
	return &PayoutExecutor{
		cfg:                    cfg,
		horizonClient:          horizonClientGetter,
		payoutsCache:           payoutsCache,
		lastTxHashes:           make([]string, 0),
		TotalAmountDistributed: 0.0,
		PaidWallets:            make(map[string]bool),
		FailedPayouts:          make([]*models.CalculatedPayout, 0), // Changed to slice of pointers
	}
}

// UpdateConfig actualiza la configuración del ejecutor de pagos
func (p *PayoutExecutor) UpdateConfig(cfg *config.Config) {
	p.cfg = cfg
}

// ExecutePayouts ejecuta los pagos de recompensas para un programa específico
func (p *PayoutExecutor) ExecutePayouts(program models.RewardProgram) error {
	logrus.WithField("program", program.ProgramID).Info("Iniciando ejecución de pagos de recompensas por lotes")

	p.TotalAmountDistributed = 0.0
	p.PaidWallets = make(map[string]bool)
	p.FailedPayouts = make([]*models.CalculatedPayout, 0) // Changed to slice of pointers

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
		return nil
	}

	logrus.WithFields(logrus.Fields{
		"program":     program.ProgramID,
		"dist_acct":   program.DistributionAccountPublicKey[:12] + "...",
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

	rewardAssetBalanceStr, errReward := p.FetchDistributionAccountBalance(program.DistributionAccountPublicKey, program.RewardAsset)
	nativeBalanceStr, errNative := p.FetchDistributionAccountBalance(program.DistributionAccountPublicKey, models.Asset{Code: "XLM", Issuer: ""})

	if errReward != nil || errNative != nil {
		logrus.WithFields(logrus.Fields{
			"program": program.ProgramID, "reward_err": errReward, "native_err": errNative,
		}).Error("PRE-CHECK FALLIDO: No se pudo obtener el balance de la cuenta de distribución.")
		return fmt.Errorf("fallo al obtener balance para pre-chequeo: reward_err=%v, native_err=%v", errReward, errNative)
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
		return fmt.Errorf("fondos insuficientes del activo de recompensa (%s): requerido %.7f, disponible %.7f", program.RewardAsset.Code, totalRequiredRewardAmount, rewardAssetBalance)
	}
	if nativeBalance < estimatedFeeXLM {
		logrus.WithFields(logrus.Fields{
			"program": program.ProgramID, "required_fees": estimatedFeeXLM, "available_native": nativeBalance,
		}).Error("PRE-CHECK FALLIDO: Fondos insuficientes de XLM para cubrir tasas estimadas.")
		return fmt.Errorf("fondos insuficientes de XLM para tasas: requerido %.7f, disponible %.7f", estimatedFeeXLM, nativeBalance)
	}
	logrus.WithField("program", program.ProgramID).Info("PRE-CHECK OK: Fondos suficientes detectados.")
	// --- Fin Pre-flight Balance Check ---

	operationsBatch := make([]txnbuild.Operation, 0, stellarOpsPerTxLimit)
	// payoutsInCurrentBatch should also be a slice of pointers
	payoutsInCurrentBatch := make([]*models.CalculatedPayout, 0, stellarOpsPerTxLimit)

	for i, payout := range rewardsToProcess { // payout is *models.CalculatedPayout
		paymentAmount, err := strconv.ParseFloat(payout.Amount, 64)
		if err != nil {
			logrus.WithFields(logrus.Fields{
				"program": program.ProgramID, "account": payout.Account, "amount": payout.Amount, "error": err,
			}).Error("Error al parsear monto para la operación de pago, añadiendo a fallidos.")
			p.FailedPayouts = append(p.FailedPayouts, payout) // payout is already a pointer
			continue
		}

		op := txnbuild.Payment{
			Destination: payout.Account,
			Asset:       program.RewardAsset.ToAsset(),
			Amount:      fmt.Sprintf("%.7f", paymentAmount),
		}
		operationsBatch = append(operationsBatch, &op)
		payoutsInCurrentBatch = append(payoutsInCurrentBatch, payout) // payout is already a pointer

		if len(operationsBatch) == stellarOpsPerTxLimit || i == len(rewardsToProcess)-1 {
			logrus.WithFields(logrus.Fields{
				"program":    program.ProgramID,
				"batch_size": len(operationsBatch),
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
						explorerLink := stellar.GetStellarExplorerLink(txHash, p.cfg.Network)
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
					logrus.WithFields(logrus.Fields{
						"program": program.ProgramID, "batch_size": len(operationsBatch), "error": batchErr.Error(),
						"title": herr.Problem.Title, "status": herr.Problem.Status, "detail": herr.Problem.Detail, "attempt": attempt + 1,
					}).Warn("Error de Horizon al enviar lote de pagos.")
					
					if herr.Problem.Extras != nil { // Check if Extras map exists
						if resultCodesVal, ok := herr.Problem.Extras["result_codes"]; ok && resultCodesVal != nil { // Check for "result_codes" key
							logrus.WithField("result_codes", resultCodesVal).Error("Error de transacción de Horizon (con result_codes), marcando como terminal para el lote.")
							isTerminalError = true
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

			if batchSuccessful {
				for _, successfulPayout := range payoutsInCurrentBatch { // successfulPayout is *models.CalculatedPayout
					parsedAmount, _ := strconv.ParseFloat(successfulPayout.Amount, 64)
					p.TotalAmountDistributed += parsedAmount
					p.PaidWallets[successfulPayout.Account] = true
					p.payoutsCache.MarkAsPaid(program.ProgramID, successfulPayout.Account)
				}
			} else {
				logrus.WithFields(logrus.Fields{
					"program": program.ProgramID, "batch_size": len(operationsBatch), "error": batchErr.Error(), 
				}).Error("FALLO PERSISTENTE DEL LOTE: El lote de pagos falló después de todos los reintentos.")
				for _, failedPayout := range payoutsInCurrentBatch { // failedPayout is *models.CalculatedPayout
					p.FailedPayouts = append(p.FailedPayouts, failedPayout) // Append pointer directly
				}
			}

			operationsBatch = make([]txnbuild.Operation, 0, stellarOpsPerTxLimit)
			payoutsInCurrentBatch = make([]*models.CalculatedPayout, 0, stellarOpsPerTxLimit) // Reset with pointer type

			if i < len(rewardsToProcess)-1 && len(rewardsToProcess) > stellarOpsPerTxLimit { 
				logrus.Infof("Pausa de %v antes del siguiente lote...", pauseBetweenBatches)
				time.Sleep(pauseBetweenBatches)
			}
		}
	}

	logrus.WithFields(logrus.Fields{
		"program":             program.ProgramID,
		"total_distributed":   fmt.Sprintf("%.7f", p.TotalAmountDistributed),
		"unique_wallets_paid": len(p.PaidWallets),
		"persistent_failures": len(p.FailedPayouts),
		"tx_hashes_recorded":  len(p.lastTxHashes),
	}).Info("Ejecución de pagos por lotes completada.")
	return nil
}

// GetPayoutSummary devuelve el total distribuido y el número de wallets únicas pagadas.
func (p *PayoutExecutor) GetPayoutSummary() (totalDistributed float64, uniqueWalletsPaid int) {
	return p.TotalAmountDistributed, len(p.PaidWallets)
}

// GetFailedPayouts devuelve la lista de pagos que fallaron persistentemente en la última ejecución.
func (p *PayoutExecutor) GetFailedPayouts() []*models.CalculatedPayout { // Changed return type
	// Devuelve una copia de la slice de punteros
	failedCopy := make([]*models.CalculatedPayout, len(p.FailedPayouts)) // Changed type
	copy(failedCopy, p.FailedPayouts)
	return failedCopy
}

// FetchDistributionAccountBalance obtiene el saldo del activo de recompensa para la cuenta de distribución.
func (p *PayoutExecutor) FetchDistributionAccountBalance(accountID string, asset models.Asset) (string, error) {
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
	return "0.0000000", nil 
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
