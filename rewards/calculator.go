// calculator.go - Implementación del cálculo de recompensas
package rewards

import (
	"fmt"
	"strconv"

	"github.com/munay/xshib-rewards-system/config"
	"github.com/munay/xshib-rewards-system/models"
	"github.com/sirupsen/logrus"
	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/txnbuild"
	"github.com/stellar/go/xdr"
	"crypto/sha256"
	"bytes"
)

// Calculator maneja el cálculo de recompensas para los programas
type Calculator struct {
	cfg           *config.Config
	horizonClient func() *horizonclient.Client
	payoutsCache  *models.PayoutsCache
}

// NewCalculator crea una nueva instancia del calculador de recompensas
func NewCalculator(cfg *config.Config, horizonClientGetter func() *horizonclient.Client, payoutsCache *models.PayoutsCache) *Calculator {
	return &Calculator{
		cfg:           cfg,
		horizonClient: horizonClientGetter,
		payoutsCache:  payoutsCache,
	}
}

// UpdateConfig actualiza la configuración del calculador
func (c *Calculator) UpdateConfig(cfg *config.Config) {
	c.cfg = cfg
}

// CalculateRewards calcula las recompensas para un programa específico
func (c *Calculator) CalculateRewards(program models.RewardProgram) error {
	logrus.WithField("program", program.ProgramID).Info("Iniciando cálculo de recompensas")

	// Obtener balances de los participantes
	balances, err := c.getParticipantBalances(program)
	if err != nil {
		return err
	}

	// Calcular recompensas basadas en los balances
	rewards := c.calculateRewardsFromBalances(program, balances)

	// Almacenar recompensas calculadas en el cache
	c.payoutsCache.StoreRewards(program.ProgramID, rewards)

	logrus.WithFields(logrus.Fields{
		"program":      program.ProgramID,
		"participants": len(rewards),
	}).Info("Cálculo de recompensas completado")

	return nil
}

// getParticipantBalances obtiene los balances de los participantes del programa
func (c *Calculator) getParticipantBalances(program models.RewardProgram) (map[string]string, error) {
	switch program.Type {
	case "holding":
		if program.TargetAsset == nil {
			return nil, fmt.Errorf("target_asset is required for program type '%s'", program.Type)
		}
		balances, err := c.fetchBalancesForAsset(program.TargetAsset)
		if err != nil {
			return nil, fmt.Errorf("error getting participant balances for type '%s': %w", program.Type, err)
		}
		return balances, nil
	case "liquidity_pool":
		if program.LiquidityProgram.PoolID == "" && len(program.LiquidityProgram.PoolAssets) < 2 {
			return nil, fmt.Errorf("pool_id or at least two pool_assets are required for program type '%s'", program.Type)
		}
		balances, err := c.fetchLiquidityPoolShareBalances(program.LiquidityProgram)
		if err != nil {
			return nil, fmt.Errorf("error getting participant balances for type '%s': %w", program.Type, err)
		}
		return balances, nil
	default:
		logrus.WithField("type", program.Type).Error("Unsupported program type")
		return nil, models.ErrUnsupportedProgramType
	}
}

// fetchBalancesForAsset fetches balances for a specific asset across all accounts.
// Note: This is a simplified approach. Real-world scenarios might need pagination
// or more targeted fetching based on known participants.
func (c *Calculator) fetchBalancesForAsset(asset *models.Asset) (map[string]string, error) {
	balances := make(map[string]string)
	client := c.horizonClient()

	assetStr := "native"
	if asset.Issuer != "" {
		assetStr = fmt.Sprintf("%s:%s", asset.Code, asset.Issuer)
	}

	// Request accounts holding the asset. Limit might need adjustment.
	accountsRequest := horizonclient.AccountsRequest{
		Asset: assetStr,
		Limit: 200, // Adjust limit as needed, consider pagination for large holder counts
	}

	logrus.WithField("asset", assetStr).Info("Fetching account balances")

	// Loop through pages of accounts
	for {
		resp, err := client.Accounts(accountsRequest)
		if err != nil {
			hErr := horizonclient.GetError(err)
			if hErr != nil {
				logrus.WithFields(logrus.Fields{
					"status": hErr.Problem.Status,
					"detail": hErr.Problem.Detail,
				}).Error("Horizon error fetching accounts")
			}
			return nil, fmt.Errorf("error fetching accounts from Horizon: %w", err)
		}

		for _, account := range resp.Embedded.Records {
			for _, balance := range account.Balances {
				if (balance.Asset.Type == "native" && asset.Issuer == "") || (balance.Asset.Code == asset.Code && balance.Asset.Issuer == asset.Issuer) {
					balances[account.AccountID] = balance.Balance
					break // Found the target asset balance for this account
				}
			}
		}

		// Check if there are records and if there's a next page
		if len(resp.Embedded.Records) == 0 {
			// No records in this page, break the loop
			break
		}

		if resp.Links.Next.Href == "" {
			// No next page link, break the loop
			break
		}

		// Prepare request for the next page
		// Access the last record only if there are records
		accountsRequest.Cursor = resp.Embedded.Records[len(resp.Embedded.Records)-1].PagingToken()
		// No need to check err here, PagingToken() on a valid record shouldn't return an error
	}

	logrus.WithFields(logrus.Fields{
		"asset":          assetStr,
		"accounts_found": len(balances),
	}).Info("Finished fetching balances")

	return balances, nil
}

// constructLiquidityPoolID creates a liquidity pool ID from assets and fee
func constructLiquidityPoolID(assetA, assetB txnbuild.Asset, fee int32) (string, error) {
	// Convert txnbuild.Asset to xdr.Asset
	xdrAssetA, err := assetA.ToXDR()
	if err != nil {
		return "", fmt.Errorf("error converting asset A to XDR: %w", err)
	}
	xdrAssetB, err := assetB.ToXDR()
	if err != nil {
		return "", fmt.Errorf("error converting asset B to XDR: %w", err)
	}

	// Create liquidity pool parameters
	poolParams := xdr.LiquidityPoolParameters{
		Type: xdr.LiquidityPoolTypeLiquidityPoolConstantProduct,
		ConstantProduct: &xdr.LiquidityPoolConstantProductParameters{
			AssetA: xdrAssetA,
			AssetB: xdrAssetB,
			Fee:    xdr.Int32(fee), // Fee is Int32
		},
	}
	
	// Marshal to XDR format
	var buffer bytes.Buffer
	// Corrected xdr.Marshal call and removed redundancy
	_, err = xdr.Marshal(&buffer, poolParams) // err was declared by assetX.ToXDR() calls above, so use =
	if err != nil {
		return "", fmt.Errorf("error marshaling liquidity pool parameters: %w", err)
	}

	// Calculate SHA-256 hash
	hash := sha256.Sum256(buffer.Bytes())
	return fmt.Sprintf("%x", hash[:]), nil
}

// isExcluded checks if an account should be excluded from rewards.
func isExcluded(accountID string, program models.RewardProgram) bool {
	// Exclude the distribution account itself
	if accountID == program.DistributionAccountPublicKey {
		return true
	}
	// Check against the excluded list
	for _, excluded := range program.ExcludedAccounts {
		if accountID == excluded {
			return true
		}
	}
	return false
}

// calculateRewardsFromBalances calcula las recompensas basadas en los balances, excluyendo cuentas especificadas.
func (c *Calculator) calculateRewardsFromBalances(program models.RewardProgram, balances map[string]string) []*models.CalculatedPayout {
	var totalEligibleBalance float64
	eligibleBalances := make(map[string]float64)

	logrus.WithFields(logrus.Fields{
		"program_id":        program.ProgramID,
		"initial_count":     len(balances),
		"distributor":       program.DistributionAccountPublicKey,
		"excluded_config":   len(program.ExcludedAccounts),
	}).Debug("Filtrando participantes excluidos...")

	// 1. Filter out excluded accounts and calculate total eligible balance
	for account, balanceStr := range balances {
		if isExcluded(account, program) {
			logrus.WithFields(logrus.Fields{
				"program_id": program.ProgramID,
				"account":    account,
			}).Debug("Excluyendo cuenta de recompensas.")
			continue // Skip this account
		}

		balance, err := strconv.ParseFloat(balanceStr, 64)
		if err != nil {
			logrus.WithFields(logrus.Fields{"account": account, "balance": balanceStr, "error": err}).Warn("No se pudo convertir el balance a float64, ignorando cuenta para cálculo.")
			continue
		}

		// Add to eligible list and sum balance only if not excluded and balance is valid
		eligibleBalances[account] = balance
		totalEligibleBalance += balance
	}

	logrus.WithFields(logrus.Fields{
		"program_id":           program.ProgramID,
		"eligible_count":       len(eligibleBalances),
		"total_eligible_balance": totalEligibleBalance,
	}).Debug("Filtrado completado.")


	// 2. Calculate rewards based on eligible balances
	totalReward, err := strconv.ParseFloat(program.TotalRewardAmountPerPayout, 64)
	if err != nil {
		logrus.WithFields(logrus.Fields{
			"program_id": program.ProgramID,
			"total_reward_amount_per_payout": program.TotalRewardAmountPerPayout,
			"error": err,
		}).Error("No se pudo convertir total_reward_amount_per_payout a float64. No se calcularán recompensas.")
		return nil // Cannot proceed without a valid total reward amount
	}

	payouts := []*models.CalculatedPayout{}
	if totalEligibleBalance > 0 && totalReward > 0 { // Ensure there's balance and reward to distribute
		for account, balance := range eligibleBalances {
			proportion := balance / totalEligibleBalance
			amount := proportion * totalReward

			// Ensure calculated amount is not zero or negative due to precision issues
			if amount <= 0 {
				logrus.WithFields(logrus.Fields{
					"program_id": program.ProgramID,
					"account":    account,
					"balance":    balance,
					"proportion": proportion,
					"amount":     amount,
				}).Warn("Monto de recompensa calculado es cero o negativo, saltando pago.")
				continue
			}

			logrus.WithFields(logrus.Fields{
				"program_id": program.ProgramID,
				"account":    account,
				"balance":    balance,
				"proportion": proportion,
				"amount":     amount,
			}).Debug("Calculando recompensa para cuenta elegible")
			payout := &models.CalculatedPayout{
				Account: account,
				Amount:  fmt.Sprintf("%.7f", amount), // Format with 7 decimal places for Stellar
				Paid:    false,
			}
			payouts = append(payouts, payout)
		}
	} else {
		logrus.WithFields(logrus.Fields{
			"program_id":           program.ProgramID,
			"total_eligible_balance": totalEligibleBalance,
			"total_reward":         totalReward,
		}).Warn("No se generaron pagos porque el balance total elegible o el monto total de recompensa es cero o menor.")
	}

	logrus.WithFields(logrus.Fields{
		"program_id":           program.ProgramID,
		"total_eligible_balance": totalEligibleBalance,
		"total_reward":         totalReward,
		"eligible_accounts":    len(eligibleBalances),
		"payouts_generated":    len(payouts),
	}).Info("Cálculo de recompensas para cuentas elegibles completado")
	return payouts
}

// fetchLiquidityPoolShareBalances fetches balances of liquidity pool shares for participants.
func (c *Calculator) fetchLiquidityPoolShareBalances(lpConfig models.LiquidityProgramConfig) (map[string]string, error) {
	balances := make(map[string]string)
	client := c.horizonClient()

	// Determine the liquidity pool ID
	poolID := lpConfig.PoolID
	if poolID == "" {
		// If PoolID is not provided, construct it from PoolAssets
		// This requires sorting the assets and then hashing them with the fee.
		// Assuming a fee of 30 points (0.0003) which is standard.
		if len(lpConfig.PoolAssets) != 2 {
			return nil, fmt.Errorf("exactly two pool_assets are required to construct pool_id")
		}

		// Sort assets by their canonical order
		assetA := lpConfig.PoolAssets[0].ToAsset()
		assetB := lpConfig.PoolAssets[1].ToAsset()

		// --- DEBUG LOGGING START ---
		logrus.WithFields(logrus.Fields{
			"assetA_before_sort_code":   assetA.GetCode(),
			"assetA_before_sort_issuer": assetA.GetIssuer(),
			"assetB_before_sort_code":   assetB.GetCode(),
			"assetB_before_sort_issuer": assetB.GetIssuer(),
		}).Debug("LP Assets before sorting")
		// --- DEBUG LOGGING END ---

		// Compare assets directly since CompareAssets is removed
		if assetA.GetCode() > assetB.GetCode() ||
			(assetA.GetCode() == assetB.GetCode() && assetA.GetIssuer() > assetB.GetIssuer()) {
			assetA, assetB = assetB, assetA
		}

		// --- DEBUG LOGGING START ---
		logrus.WithFields(logrus.Fields{
			"assetA_after_sort_code":   assetA.GetCode(),
			"assetA_after_sort_issuer": assetA.GetIssuer(),
			"assetB_after_sort_code":   assetB.GetCode(),
			"assetB_after_sort_issuer": assetB.GetIssuer(),
		}).Debug("LP Assets after sorting")
		// --- DEBUG LOGGING END ---


		// Construct the pool ID using the new method from xdr package
		var err error
		poolID, err = constructLiquidityPoolID(assetA, assetB, txnbuild.LiquidityPoolFeeV18)
		if err != nil {
			return nil, fmt.Errorf("error constructing liquidity pool ID from assets: %w", err)
		}

		// Explicitly format asset strings for logging to bypass potential GetCode() issue in log context
		assetAString := ""
		if assetA.IsNative() {
			assetAString = "XLM:" // Correct representation for native asset
		} else {
			assetAString = fmt.Sprintf("%s:%s", assetA.GetCode(), assetA.GetIssuer())
		}
		assetBString := fmt.Sprintf("%s:%s", assetB.GetCode(), assetB.GetIssuer())

		logrus.WithFields(logrus.Fields{
			"asset_a": assetAString, // Use explicitly formatted string
			"asset_b": assetBString,
			"pool_id": poolID,
		}).Info("Constructed liquidity pool ID from assets")
	}

	// Request accounts participating in the liquidity pool
	accountsRequest := horizonclient.AccountsRequest{
		LiquidityPool: poolID,
		Limit:         200, // Adjust limit as needed, consider pagination
	}

	logrus.WithField("pool_id", poolID).Info("Fetching liquidity pool share balances")

	// Loop through pages of accounts
	for {
		resp, err := client.Accounts(accountsRequest)
		if err != nil {
			hErr := horizonclient.GetError(err)
			if hErr != nil {
				logrus.WithFields(logrus.Fields{
					"status": hErr.Problem.Status,
					"detail": hErr.Problem.Detail,
				}).Error("Horizon error fetching accounts for liquidity pool shares")
			}
			return nil, fmt.Errorf("error fetching accounts from Horizon for liquidity pool shares: %w", err)
		}

		for _, account := range resp.Embedded.Records {
			for _, balance := range account.Balances {
				// Check if the balance is for the specific liquidity pool share
				if balance.Asset.Type == "liquidity_pool_shares" && balance.LiquidityPoolId == poolID {
					balances[account.AccountID] = balance.Balance
					break // Found the liquidity pool share balance for this account
				}
			}
		}

		// Check if there are records and if there's a next page
		if len(resp.Embedded.Records) == 0 {
			// No records in this page, break the loop
			break
		}

		if resp.Links.Next.Href == "" {
			// No next page link, break the loop
		} else {
			// Prepare request for the next page
			accountsRequest.Cursor = resp.Embedded.Records[len(resp.Embedded.Records)-1].PagingToken()
		}
	}

	logrus.WithFields(logrus.Fields{
		"pool_id":        poolID,
		"accounts_found": len(balances),
	}).Info("Finished fetching liquidity pool share balances")

	return balances, nil
}
