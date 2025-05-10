// calculator.go - Implementación del cálculo de recompensas
package rewards

import (
	"fmt"
	// "strconv" // No longer needed as balances are handled with decimal
	"bytes"
	"crypto/sha256"

	"github.com/munay/xshib-rewards-system/config"
	"github.com/munay/xshib-rewards-system/models"
	"github.com/shopspring/decimal"
	"github.com/sirupsen/logrus"
	"errors" // Import errors package
	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/txnbuild"
	"github.com/stellar/go/xdr"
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

// CalculateRewards calcula las recompensas para un programa específico.
// Devuelve:
// - []*models.CalculatedPayout: La lista de pagos calculados.
// - []models.CalculationSkippedDetail: Detalles de los participantes omitidos.
// - int: Número total de participantes considerados inicialmente (antes de filtros).
// - int: Número total de participantes elegibles (después de todos los filtros de cálculo).
// - error: Cualquier error que ocurra durante el proceso.
func (c *Calculator) CalculateRewards(program models.RewardProgram) ([]*models.CalculatedPayout, []models.CalculationSkippedDetail, int, int, error) {
	logrus.WithField("program", program.ProgramID).Info("Iniciando cálculo de recompensas")

	// Obtener balances de los participantes
	balances, err := c.getParticipantBalances(program)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	initialParticipantsCount := len(balances)

	// Calcular recompensas basadas en los balances
	rewards, skippedDetails, eligibleParticipantsCount := c.calculateRewardsFromBalances(program, balances)

	// Almacenar recompensas calculadas en el cache
	c.payoutsCache.StoreRewards(program.ProgramID, rewards)

	logrus.WithFields(logrus.Fields{
		"program":           program.ProgramID,
		"initial_fetched":   initialParticipantsCount,
		"eligible_for_calc": eligibleParticipantsCount,
		"payouts_calc":      len(rewards),
		"skipped_in_calc":   len(skippedDetails),
	}).Info("Cálculo de recompensas completado")

	return rewards, skippedDetails, initialParticipantsCount, eligibleParticipantsCount, nil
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
	pageCount := 0
	for {
		pageCount++
		logrus.WithFields(logrus.Fields{
			"asset":   assetStr,
			"page":    pageCount,
			"cursor":  accountsRequest.Cursor,
		}).Trace("Fetching page of account balances") // Changed to Trace

		resp, err := client.Accounts(accountsRequest)
		if err != nil {
			hErr := horizonclient.GetError(err)
			if hErr != nil {
				logrus.WithFields(logrus.Fields{
					"asset":  assetStr,
					"page":   pageCount,
					"status": hErr.Problem.Status,
					"detail": hErr.Problem.Detail,
				}).Error("Horizon error fetching accounts page")
			}
			return nil, fmt.Errorf("error fetching accounts page %d from Horizon: %w", pageCount, err)
		}

		logrus.WithFields(logrus.Fields{
			"asset":          assetStr,
			"page":           pageCount,
			"records_in_page": len(resp.Embedded.Records),
		}).Trace("Processing account balances from page") // Changed to Trace

		for _, account := range resp.Embedded.Records {
			foundBalanceForAccount := false
			for _, balance := range account.Balances {
				if (balance.Asset.Type == "native" && asset.Issuer == "") || (balance.Asset.Code == asset.Code && balance.Asset.Issuer == asset.Issuer) {
					balances[account.AccountID] = balance.Balance
					foundBalanceForAccount = true
					logrus.WithFields(logrus.Fields{
						"asset":    assetStr,
						"account":  account.AccountID,
						"balance":  balance.Balance,
					}).Trace("Found target asset balance for account") // Changed to Trace
					break // Found the target asset balance for this account
				}
			}
			if !foundBalanceForAccount {
				logrus.WithFields(logrus.Fields{
					"asset":   assetStr,
					"account": account.AccountID,
				}).Trace("Target asset balance not found for account in this page's records") // Changed to Trace
			}
		}

		// Check if there are records and if there's a next page
		if len(resp.Embedded.Records) == 0 {
			logrus.WithFields(logrus.Fields{
				"asset": assetStr,
				"page":  pageCount,
			}).Debug("No records in this page, ending pagination.") // Changed to Debug from Info
			break
		}

		if resp.Links.Next.Href == "" {
			logrus.WithFields(logrus.Fields{
				"asset": assetStr,
				"page":  pageCount,
			}).Debug("No next page link, ending pagination.") // Changed to Debug from Info
			break
		}

		// Prepare request for the next page
		accountsRequest.Cursor = resp.Embedded.Records[len(resp.Embedded.Records)-1].PagingToken()
		logrus.WithFields(logrus.Fields{
			"asset":    assetStr,
			"next_page_cursor": accountsRequest.Cursor,
		}).Trace("Preparing for next page.") // Changed to Trace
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
// Devuelve los payouts calculados, una lista de detalles de los participantes saltados, y el conteo de participantes elegibles.
func (c *Calculator) calculateRewardsFromBalances(program models.RewardProgram, balances map[string]string) ([]*models.CalculatedPayout, []models.CalculationSkippedDetail, int) {
	var totalEligibleBalanceDecimal decimal.Decimal = decimal.Zero // Use decimal for precision from the start
	eligibleBalances := make(map[string]decimal.Decimal)           // Store eligible balances as decimal
	skippedDetails := []models.CalculationSkippedDetail{}
	// initialConsideredCount := len(balances) // Already available one level up

	logrus.WithFields(logrus.Fields{
		"program_id":      program.ProgramID,
		"fetched_count":   len(balances), // This is total accounts fetched for asset/LP
		"distributor":     program.DistributionAccountPublicKey,
		"excluded_config": len(program.ExcludedAccounts),
	}).Debug("Filtrando participantes y aplicando criterios de elegibilidad...")

	// 1. Filter out excluded accounts and calculate total eligible balance
	for accountID, balanceStr := range balances {
		if isExcluded(accountID, program) {
			logrus.WithFields(logrus.Fields{"program_id": program.ProgramID, "account": accountID}).Debug("Cuenta excluida por configuración.")
			skippedDetails = append(skippedDetails, models.CalculationSkippedDetail{
				AccountID:       accountID,
				ProgramID:       program.ProgramID,
				Reason:          "EXCLUDED_BY_CONFIG",
				OriginalBalance: balanceStr,
			})
			continue
		}

		balanceDecimal, err := decimal.NewFromString(balanceStr)
		if err != nil {
			logrus.WithFields(logrus.Fields{"account": accountID, "balance": balanceStr, "error": err}).Warn("No se pudo convertir el balance a decimal, ignorando cuenta.")
			skippedDetails = append(skippedDetails, models.CalculationSkippedDetail{
				AccountID:       accountID,
				ProgramID:       program.ProgramID,
				Reason:          "BALANCE_PARSE_ERROR",
				OriginalBalance: balanceStr,
				Details:         err.Error(),
			})
			continue
		}

		if balanceDecimal.LessThanOrEqual(decimal.Zero) {
			logrus.WithFields(logrus.Fields{"program_id": program.ProgramID, "account": accountID, "balance": balanceStr}).Debug("Balance es cero o negativo, excluyendo de elegibles.")
			skippedDetails = append(skippedDetails, models.CalculationSkippedDetail{
				AccountID:       accountID,
				ProgramID:       program.ProgramID,
				Reason:          "BALANCE_ZERO_OR_NEGATIVE",
				OriginalBalance: balanceStr,
			})
			continue
		}

		// Minimum balance checks have been removed.
		// The BALANCE_ZERO_OR_NEGATIVE check (above) ensures only positive balances proceed.
		// The REWARD_ASSET_TRUSTLINE check (below) ensures they can receive the reward.
		
		// Check for Reward Asset Trustline (if not XLM)
		if program.RewardAsset.Code != "XLM" {
			hasTrustline, errTrust := c.checkTrustline(accountID, program.RewardAsset)
			if errTrust != nil {
				rewardAssetStr := program.RewardAsset.Code
				if program.RewardAsset.Issuer != "" {
					rewardAssetStr = fmt.Sprintf("%s:%s", program.RewardAsset.Code, program.RewardAsset.Issuer)
				}
				logrus.WithFields(logrus.Fields{
					"program_id": program.ProgramID, "account": accountID, "reward_asset": rewardAssetStr, "error": errTrust,
				}).Error("Error checking trustline for reward asset, skipping participant.")
				skippedDetails = append(skippedDetails, models.CalculationSkippedDetail{
					AccountID:       accountID,
					ProgramID:       program.ProgramID,
					Reason:          "REWARD_ASSET_TRUSTLINE_CHECK_ERROR",
					OriginalBalance: balanceStr,
					Details:         errTrust.Error(),
				})
				continue
			}
			if !hasTrustline {
				rewardAssetStr := program.RewardAsset.Code
				if program.RewardAsset.Issuer != "" {
					rewardAssetStr = fmt.Sprintf("%s:%s", program.RewardAsset.Code, program.RewardAsset.Issuer)
				}
				logrus.WithFields(logrus.Fields{
					"program_id": program.ProgramID, "account": accountID, "reward_asset": rewardAssetStr,
				}).Debug("Account does not have trustline for reward asset, skipping.")
				skippedDetails = append(skippedDetails, models.CalculationSkippedDetail{
					AccountID:       accountID,
					ProgramID:       program.ProgramID,
					Reason:          "NO_REWARD_ASSET_TRUSTLINE",
					OriginalBalance: balanceStr,
					Details:         fmt.Sprintf("Missing trustline for %s", rewardAssetStr),
				})
				continue
			}
		}

		eligibleBalances[accountID] = balanceDecimal
		totalEligibleBalanceDecimal = totalEligibleBalanceDecimal.Add(balanceDecimal)
	}

	logrus.WithFields(logrus.Fields{
		"program_id":             program.ProgramID,
		"eligible_count":         len(eligibleBalances),
		"total_eligible_balance": totalEligibleBalanceDecimal.String(),
	}).Debug("Filtrado y suma de balances elegibles completado.")

	// 2. Calculate rewards based on eligible balances
	totalRewardDecimal, err := decimal.NewFromString(program.TotalRewardAmountPerPayout)
	if err != nil {
		logrus.WithFields(logrus.Fields{
			"program_id":                     program.ProgramID,
			"total_reward_amount_per_payout": program.TotalRewardAmountPerPayout,
			"error":                          err,
		}).Error("No se pudo convertir total_reward_amount_per_payout a decimal. No se calcularán recompensas.")
		// Add all initially eligible participants to skippedDetails as calculation cannot proceed
		for accountID, bal := range eligibleBalances {
			skippedDetails = append(skippedDetails, models.CalculationSkippedDetail{
				AccountID:       accountID,
				ProgramID:       program.ProgramID,
				Reason:          "TOTAL_REWARD_PARSE_ERROR",
				OriginalBalance: bal.String(),
				Details:         "Total reward amount for program is invalid: " + err.Error(),
			})
		}
		return nil, skippedDetails, len(eligibleBalances)
	}

	payouts := []*models.CalculatedPayout{}
	if totalEligibleBalanceDecimal.GreaterThan(decimal.Zero) && totalRewardDecimal.GreaterThan(decimal.Zero) {
		for accountID, balanceDecimal := range eligibleBalances {
			proportion := balanceDecimal.Div(totalEligibleBalanceDecimal)
			rewardAmountDecimal := proportion.Mul(totalRewardDecimal)

			if rewardAmountDecimal.LessThanOrEqual(decimal.Zero) {
				logrus.WithFields(logrus.Fields{
					"program_id": program.ProgramID, "account": accountID, "balance": balanceDecimal.String(),
					"proportion": proportion.String(), "reward_amount": rewardAmountDecimal.String(),
				}).Warn("Monto de recompensa calculado es cero o negativo, saltando pago.")
				skippedDetails = append(skippedDetails, models.CalculationSkippedDetail{
					AccountID:       accountID,
					ProgramID:       program.ProgramID,
					Reason:          "CALCULATED_REWARD_IS_ZERO_OR_NEGATIVE",
					OriginalBalance: balanceDecimal.String(),
					Details:         fmt.Sprintf("Calculated: %s", rewardAmountDecimal.StringFixed(7)),
				})
				continue
			}

			logrus.WithFields(logrus.Fields{
				"program_id": program.ProgramID, "account": accountID, "balance": balanceDecimal.String(),
				"proportion": proportion.String(), "reward_amount": rewardAmountDecimal.StringFixed(7),
			}).Debug("Calculando recompensa para cuenta elegible")

			payout := &models.CalculatedPayout{
				Account: accountID,
				Amount:  rewardAmountDecimal.StringFixed(7), // Format with 7 decimal places for Stellar
				Paid:    false,
			}
			payouts = append(payouts, payout)
		}
	} else {
		logrus.WithFields(logrus.Fields{
			"program_id":             program.ProgramID,
			"total_eligible_balance": totalEligibleBalanceDecimal.String(),
			"total_reward":           totalRewardDecimal.String(),
		}).Warn("No se generaron pagos porque el balance total elegible o el monto total de recompensa es cero o menor.")
		// Add all initially eligible participants to skippedDetails
		for accountID, bal := range eligibleBalances {
			skippedDetails = append(skippedDetails, models.CalculationSkippedDetail{
				AccountID:       accountID,
				ProgramID:       program.ProgramID,
				Reason:          "NO_REWARD_OR_NO_ELIGIBLE_BALANCE",
				OriginalBalance: bal.String(),
				Details:         fmt.Sprintf("Total Eligible Balance: %s, Total Reward: %s", totalEligibleBalanceDecimal.String(), totalRewardDecimal.String()),
			})
		}
	}

	logrus.WithFields(logrus.Fields{
		"program_id":             program.ProgramID,
		"total_eligible_balance": totalEligibleBalanceDecimal.String(),
		"total_reward":           totalRewardDecimal.String(),
		"eligible_accounts":      len(eligibleBalances), // Accounts that passed initial filters
		"payouts_generated":      len(payouts),
		"skipped_in_calc":        len(skippedDetails),
	}).Info("Cálculo de recompensas para cuentas elegibles completado")
	return payouts, skippedDetails, len(eligibleBalances)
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


// checkTrustline verifica si una cuenta tiene una línea de confianza para un activo específico.
// Similar to PayoutExecutor.checkTrustline but adapted for Calculator.
func (c *Calculator) checkTrustline(accountID string, asset models.Asset) (bool, error) {
	// No se necesita verificar trustline para XLM nativo
	if asset.Issuer == "" && asset.Code == "XLM" {
		return true, nil
	}

	client := c.horizonClient()
	if client == nil {
		return false, fmt.Errorf("horizon client no inicializado para checkTrustline en Calculator")
	}
	accountRequest := horizonclient.AccountRequest{AccountID: accountID}
	accountDetails, err := client.AccountDetail(accountRequest)
	if err != nil {
		var herr *horizonclient.Error
		if errors.As(err, &herr) && herr.Problem.Status == 404 {
			logrus.WithField("account_id", accountID).Warn("checkTrustline (Calculator): Cuenta no encontrada en Horizon.")
			return false, nil // Cuenta no existe, por lo tanto no tiene trustline.
		}
		logrus.WithError(err).WithField("account_id", accountID).Error("checkTrustline (Calculator): Error fetching account details")
		return false, fmt.Errorf("error al obtener detalles de cuenta %s para checkTrustline (Calculator): %w", accountID, err)
	}

	for _, balance := range accountDetails.Balances {
		if balance.Asset.Type != "native" && balance.Asset.Code == asset.Code && balance.Asset.Issuer == asset.Issuer {
			return true, nil // Trustline encontrada
		}
	}
	return false, nil // Trustline no encontrada
}
