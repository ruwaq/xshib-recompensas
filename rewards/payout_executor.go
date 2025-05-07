// payout_executor.go - Implementación del ejecutor de pagos de recompensas
package rewards

import (
	"fmt"
	"strconv"
	"time"

	"github.com/munay/xshib-rewards-system/config"
	"github.com/munay/xshib-rewards-system/models"
	"github.com/munay/xshib-rewards-system/stellar"
	"github.com/sirupsen/logrus"
	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/txnbuild"
)

// PayoutExecutor maneja la ejecución de pagos de recompensas
type PayoutExecutor struct {
	cfg           *config.Config
	horizonClient func() *horizonclient.Client
	payoutsCache  *models.PayoutsCache
	lastTxHashes  []string // Registro de hashes de transacciones recientes
}

// NewPayoutExecutor crea una nueva instancia del ejecutor de pagos
func NewPayoutExecutor(cfg *config.Config, horizonClientGetter func() *horizonclient.Client, payoutsCache *models.PayoutsCache) *PayoutExecutor {
	return &PayoutExecutor{
		cfg:           cfg,
		horizonClient: horizonClientGetter,
		payoutsCache:  payoutsCache,
		lastTxHashes:  make([]string, 0),
	}
}

// UpdateConfig actualiza la configuración del ejecutor de pagos
func (p *PayoutExecutor) UpdateConfig(cfg *config.Config) {
	p.cfg = cfg
}

// ExecutePayouts ejecuta los pagos de recompensas para un programa específico
func (p *PayoutExecutor) ExecutePayouts(program models.RewardProgram) error {
	logrus.WithField("program", program.ProgramID).Info("Iniciando ejecución de pagos de recompensas")

	// Obtener recompensas calculadas del cache
	rewards := p.payoutsCache.GetRewards(program.ProgramID)
	logrus.WithFields(logrus.Fields{
		"program":     program.ProgramID,
		"dist_acct":   program.DistributionAccountPublicKey[:12] + "...",
		"num_rewards": len(rewards),
	}).Info("Procesando pagos de recompensas")
	if len(rewards) == 0 {
		logrus.WithField("program", program.ProgramID).Info("No hay recompensas pendientes para pagar")
		return nil
	}

	// Procesar pagos en lotes para evitar sobrecargar la red
	const batchSize = 100
	var processed int

	for _, payout := range rewards {
		if processed >= batchSize {
			// Esperar antes de procesar el siguiente lote
			time.Sleep(5 * time.Second)
			processed = 0
		}

		// Ejecutar pago individual
		err := p.executePayment(program, payout.Account, payout.Amount)
		if err != nil {
			logrus.WithFields(logrus.Fields{
				"program": program.ProgramID,
				"account": payout.Account,
				"error":   err,
			}).Error("Error al ejecutar pago de recompensa")
			continue
		}

		// Marcar recompensa como pagada en el cache
		p.payoutsCache.MarkAsPaid(program.ProgramID, payout.Account)
		processed++
	}

	logrus.WithField("program", program.ProgramID).Info("Ejecución de pagos completada")
	return nil
}

// GetLastTransactionHashes devuelve los últimos hashes de transacciones ejecutadas
func (p *PayoutExecutor) GetLastTransactionHashes() []string {
	return p.lastTxHashes
}

// ClearLastTransactionHashes borra los hashes de transacciones almacenados.
func (p *PayoutExecutor) ClearLastTransactionHashes() {
	p.lastTxHashes = make([]string, 0)
	logrus.Debug("Hashes de transacciones anteriores borrados del ejecutor de pagos.")
}

// executePayment realiza un pago individual de recompensa
func (p *PayoutExecutor) executePayment(program models.RewardProgram, destinationAccount string, amountStr string) error {
	amount, err := strconv.ParseFloat(amountStr, 64)
	if err != nil {
		return fmt.Errorf("invalid amount format: %w", err)
	}
	payment := txnbuild.Payment{
		Destination: destinationAccount,
		Asset:       program.RewardAsset.ToAsset(), // Use ToAsset() for correct asset type
		Amount:      fmt.Sprintf("%.7f", amount),
	}

	err = stellar.SendTransaction(
		p.horizonClient(),
		program.DistributionAccountSecretKey,
		[]txnbuild.Operation{&payment},
		program.Memo, // Use the memo defined in the config.json for the program
	)

	if err != nil {
		return fmt.Errorf("error al enviar transacción de pago: %w", err)
	}

	// Registrar hash de transacción
	txHash := stellar.GetLastTransactionHash()
	if txHash != "" {
		p.lastTxHashes = append(p.lastTxHashes, txHash)
		// Mantener solo los últimos 10 hashes
		if len(p.lastTxHashes) > 10 {
			p.lastTxHashes = p.lastTxHashes[1:]
		}
		logrus.WithFields(logrus.Fields{
			"program":   program.ProgramID,
			"account":   destinationAccount,
			"amount":    amountStr,
			"asset":     program.RewardAsset.Code,
			"tx_hash":   txHash,
			"dist_acct": program.DistributionAccountPublicKey[:12] + "...",
		}).Info("Pago de recompensa ejecutado exitosamente")
	} else {
		logrus.WithFields(logrus.Fields{
			"program":   program.ProgramID,
			"account":   destinationAccount,
			"amount":    amountStr,
			"asset":     program.RewardAsset.Code,
			"dist_acct": program.DistributionAccountPublicKey[:12] + "...",
		}).Warn("Pago de recompensa enviado, pero no se pudo obtener el hash de la transacción")
	}

	return nil
}
