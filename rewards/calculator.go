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
	// "errors" // Import errors package - No longer needed after removing checkTrustline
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
func (c *Calculator) CalculateRewards(program models.RewardProgram, currentCyclePayoutAmount decimal.Decimal) ([]*models.CalculatedPayout, []models.CalculationSkippedDetail, int, int, error) {
	logrus.WithFields(logrus.Fields{
		"program":        program.ProgramID,
		"cycle_payout_amt": currentCyclePayoutAmount.String(),
	}).Info("Iniciando cálculo de recompensas para el ciclo actual")

	// Obtener balances de los participantes
	balances, err := c.getParticipantBalances(program)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	initialParticipantsCount := len(balances)

	// Calcular recompensas basadas en los balances, usando el monto del ciclo actual
	rewards, skippedDetails, eligibleParticipantsCount := c.calculateRewardsFromBalances(program, balances, currentCyclePayoutAmount)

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
// Ahora devuelve map[string]models.AccountBalancesInfo
func (c *Calculator) getParticipantBalances(program models.RewardProgram) (map[string]models.AccountBalancesInfo, error) {
	switch program.Type {
	case "holding":
		if program.TargetAsset == nil {
			return nil, fmt.Errorf("target_asset is required for program type '%s'", program.Type)
		}
		balancesInfo, err := c.fetchBalancesForAsset(program.TargetAsset) // Cambiado el nombre de la variable
		if err != nil {
			return nil, fmt.Errorf("error getting participant balances for type '%s': %w", program.Type, err)
		}
		return balancesInfo, nil // Devuelve balancesInfo
	case "liquidity_pool":
		if program.LiquidityProgram.PoolID == "" && len(program.LiquidityProgram.PoolAssets) < 2 {
			return nil, fmt.Errorf("pool_id or at least two pool_assets are required for program type '%s'", program.Type)
		}
		// TODO: fetchLiquidityPoolShareBalances también necesitará ser actualizado para devolver map[string]models.AccountBalancesInfo
		// Por ahora, para avanzar, podemos hacer que devuelva un error o un mapa vacío si se llama.
		// O, si el usuario se enfoca en 'holding', podemos dejarlo para un paso posterior.
		// Por simplicidad momentánea, asumiremos que el foco es 'holding' y esta parte se refactorizará después.
		// Esto causará un error de compilación si se intenta usar con LP.
		balancesInfo, err := c.fetchLiquidityPoolShareBalances(program.LiquidityProgram) // Esto necesitará cambiar
		if err != nil {
			return nil, fmt.Errorf("error getting participant balances for type '%s': %w", program.Type, err)
		}
		return balancesInfo, nil // Esto necesitará cambiar
	default:
		logrus.WithField("type", program.Type).Error("Unsupported program type")
		return nil, models.ErrUnsupportedProgramType
	}
}

// fetchBalancesForAsset fetches balances for a specific asset across all accounts.
// Ahora devuelve map[string]models.AccountBalancesInfo
func (c *Calculator) fetchBalancesForAsset(programAsset *models.Asset) (map[string]models.AccountBalancesInfo, error) {
	balancesInfo := make(map[string]models.AccountBalancesInfo) // Cambiado el tipo de mapa
	client := c.horizonClient()

	assetStr := "native"
	if programAsset.Issuer != "" {
		assetStr = fmt.Sprintf("%s:%s", programAsset.Code, programAsset.Issuer)
	}

	// Request accounts holding the asset. Limit might need adjustment.
	accountsRequest := horizonclient.AccountsRequest{
		Asset: assetStr,
		Limit: 200, // Adjust limit as needed, consider pagination for large holder counts
	}

	logrus.WithField("asset", assetStr).Info("Fetching account balances (for AccountBalancesInfo)")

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

		for _, accountRecord := range resp.Embedded.Records { // accountRecord es horizon.Account
			var targetBalanceStr string
			foundTargetAsset := false
			for _, b := range accountRecord.Balances { // b es horizon.Balance (asumiendo que el compilador estaba en lo cierto)
				// Compara con programAsset (el activo que define la participación en el programa)
				// Acceso directo a Type, Code, Issuer para horizon.Balance
				if (b.Type == "native" && programAsset.Issuer == "") || (b.Code == programAsset.Code && b.Issuer == programAsset.Issuer) {
					targetBalanceStr = b.Balance
					foundTargetAsset = true
					break
				}
			}

			if foundTargetAsset {
				targetBalDecimal, errConv := decimal.NewFromString(targetBalanceStr)
				if errConv != nil {
					logrus.WithError(errConv).WithFields(logrus.Fields{
						"account": accountRecord.AccountID, "balance_str": targetBalanceStr, "asset": assetStr,
					}).Warn("fetchBalancesForAsset: Failed to parse target asset balance string to decimal, skipping account for this asset.")
					continue // Skip this account if its target balance is unparseable
				}

				// Almacenar la información completa
				// accountRecord.Balances debería ser []horizon.Balance si el error anterior era correcto.
				// models.AccountBalancesInfo.AllHorizonBalances ahora es []horizon.Balance.
				balancesInfo[accountRecord.AccountID] = models.AccountBalancesInfo{
					TargetBalanceDecimal: targetBalDecimal,
					AllHorizonBalances:   accountRecord.Balances, // Asignación directa
				}
				logrus.WithFields(logrus.Fields{
					"asset":   assetStr, "account": accountRecord.AccountID, "target_balance": targetBalDecimal.String(),
				}).Trace("Stored AccountBalancesInfo for account")
			} else {
				logrus.WithFields(logrus.Fields{
					"asset": assetStr, "account": accountRecord.AccountID,
				}).Trace("Target asset balance not found for account in this page's records")
			}
		}

		// Check if there are records and if there's a next page
		if len(resp.Embedded.Records) == 0 {
			logrus.WithFields(logrus.Fields{
				"asset": assetStr, "page": pageCount,
			}).Debug("No records in this page, ending pagination.")
			break
		}

		if resp.Links.Next.Href == "" {
			logrus.WithFields(logrus.Fields{
				"asset": assetStr, "page": pageCount,
			}).Debug("No next page link, ending pagination.")
			break
		}

		// Prepare request for the next page
		accountsRequest.Cursor = resp.Embedded.Records[len(resp.Embedded.Records)-1].PagingToken()
		logrus.WithFields(logrus.Fields{
			"asset": assetStr, "next_page_cursor": accountsRequest.Cursor,
		}).Trace("Preparing for next page.")
	}

	logrus.WithFields(logrus.Fields{
		"asset":          assetStr,
		"accounts_found": len(balancesInfo), // Usar balancesInfo
	}).Info("Finished fetching balances (for AccountBalancesInfo)")

	return balancesInfo, nil // Devuelve balancesInfo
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
// AHORA ACEPTA map[string]models.AccountBalancesInfo
func (c *Calculator) calculateRewardsFromBalances(program models.RewardProgram, balancesInfo map[string]models.AccountBalancesInfo, currentCyclePayoutAmount decimal.Decimal) ([]*models.CalculatedPayout, []models.CalculationSkippedDetail, int) {
	var totalEligibleBalanceDecimal decimal.Decimal = decimal.Zero
	eligibleAccountInfos := make(map[string]models.AccountBalancesInfo) // Almacena AccountBalancesInfo para elegibles
	skippedDetails := []models.CalculationSkippedDetail{}

	logrus.WithFields(logrus.Fields{
		"program_id":      program.ProgramID,
		"fetched_count":   len(balancesInfo),
		"distributor":     program.DistributionAccountPublicKey,
		"excluded_config": len(program.ExcludedAccounts),
	}).Debug("Filtrando participantes y aplicando criterios de elegibilidad...")

	// 1. Filter out excluded accounts and calculate total eligible balance
	for accountID, accInfo := range balancesInfo {
		targetBalanceOriginalStr := accInfo.TargetBalanceDecimal.String() // Para logging en skippedDetails

		if isExcluded(accountID, program) {
			logrus.WithFields(logrus.Fields{"program_id": program.ProgramID, "account": accountID}).Debug("Cuenta excluida por configuración.")
			skippedDetails = append(skippedDetails, models.CalculationSkippedDetail{
				AccountID:       accountID,
				ProgramID:       program.ProgramID,
				Reason:          "EXCLUDED_BY_CONFIG",
				OriginalBalance: targetBalanceOriginalStr,
			})
			continue
		}

		// accInfo.TargetBalanceDecimal ya es decimal.Decimal, no se necesita parseo aquí.
		// El chequeo de error de parseo se hizo en fetchBalancesForAsset.

		if accInfo.TargetBalanceDecimal.LessThanOrEqual(decimal.Zero) {
			logrus.WithFields(logrus.Fields{"program_id": program.ProgramID, "account": accountID, "balance": targetBalanceOriginalStr}).Debug("Balance es cero o negativo, excluyendo de elegibles.")
			skippedDetails = append(skippedDetails, models.CalculationSkippedDetail{
				AccountID:       accountID,
				ProgramID:       program.ProgramID,
				Reason:          "BALANCE_ZERO_OR_NEGATIVE",
				OriginalBalance: targetBalanceOriginalStr,
			})
			continue
		}
		
		// Check for Reward Asset Trustline (if not XLM) - OPTIMIZADO
		if program.RewardAsset.Code != "XLM" { // Asumimos que XLM nativo siempre tiene "trustline"
			hasTrustline := false
			// accInfo.AllHorizonBalances es ahora []horizon.Balance
			for _, b := range accInfo.AllHorizonBalances { // Itera sobre los balances ya recuperados (b es horizon.Balance)
				// Acceso directo a Type, Code, Issuer para horizon.Balance
				if b.Type != "native" && b.Code == program.RewardAsset.Code && b.Issuer == program.RewardAsset.Issuer {
					hasTrustline = true
					break
				}
			}
			
			if !hasTrustline {
				rewardAssetStr := program.RewardAsset.Code
				if program.RewardAsset.Issuer != "" {
					rewardAssetStr = fmt.Sprintf("%s:%s", program.RewardAsset.Code, program.RewardAsset.Issuer)
				}
				logrus.WithFields(logrus.Fields{
					"program_id": program.ProgramID, "account": accountID, "reward_asset": rewardAssetStr,
				}).Debug("Account does not have trustline for reward asset (checked from existing balances), skipping.")
				skippedDetails = append(skippedDetails, models.CalculationSkippedDetail{
					AccountID:       accountID,
					ProgramID:       program.ProgramID,
					Reason:          "NO_REWARD_ASSET_TRUSTLINE",
					OriginalBalance: targetBalanceOriginalStr,
					Details:         fmt.Sprintf("Missing trustline for %s (checked from existing balances)", rewardAssetStr),
				})
				continue
			}
		}

		eligibleAccountInfos[accountID] = accInfo
		totalEligibleBalanceDecimal = totalEligibleBalanceDecimal.Add(accInfo.TargetBalanceDecimal)
	}

	logrus.WithFields(logrus.Fields{
		"program_id":             program.ProgramID,
		"eligible_count":         len(eligibleAccountInfos),
		"total_eligible_balance": totalEligibleBalanceDecimal.String(),
	}).Debug("Filtrado y suma de balances elegibles completado.")

	payouts := []*models.CalculatedPayout{}
	if totalEligibleBalanceDecimal.GreaterThan(decimal.Zero) && currentCyclePayoutAmount.GreaterThan(decimal.Zero) {
		for accountID, accInfo := range eligibleAccountInfos {
			balanceDecimal := accInfo.TargetBalanceDecimal // Usar el TargetBalanceDecimal almacenado
			proportion := balanceDecimal.Div(totalEligibleBalanceDecimal)
			rewardAmountDecimal := proportion.Mul(currentCyclePayoutAmount)

			// Asegurar que la recompensa se trunca/redondea a la precisión del activo antes de las comprobaciones
			// Aunque para Stellar, los montos se envían con 7 decimales, la comparación de umbral debe ser clara.
			// Por ahora, asumimos que rewardAmountDecimal ya tiene la precisión adecuada para la comparación.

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
					Details:         fmt.Sprintf("Calculated Reward: %s", rewardAmountDecimal.StringFixed(7)),
				})
				continue
			}

			// NUEVO: Comprobar si la recompensa es menor que el umbral mínimo de 1 unidad.
			minimumPayoutThreshold := decimal.NewFromInt(1)
			if rewardAmountDecimal.LessThan(minimumPayoutThreshold) {
				logrus.WithFields(logrus.Fields{
					"program_id":        program.ProgramID,
					"account":           accountID,
					"calculated_reward": rewardAmountDecimal.StringFixed(7),
					"minimum_threshold": minimumPayoutThreshold.String(),
				}).Info("Monto de recompensa calculado está por debajo del umbral mínimo de pago (1), saltando pago.")
				skippedDetails = append(skippedDetails, models.CalculationSkippedDetail{
					AccountID:       accountID,
					ProgramID:       program.ProgramID,
					Reason:          "REWARD_BELOW_MINIMUM_THRESHOLD",
					OriginalBalance: balanceDecimal.String(), // Balance del activo objetivo del participante
					Details:         fmt.Sprintf("Calculated Reward: %s, Minimum Payout: %s", rewardAmountDecimal.StringFixed(7), minimumPayoutThreshold.String()),
				})
				continue
			}

			logrus.WithFields(logrus.Fields{
				"program_id": program.ProgramID, "account": accountID, "balance": balanceDecimal.String(),
				"proportion": proportion.String(), "reward_amount": rewardAmountDecimal.StringFixed(7),
			}).Debug("Calculando recompensa para cuenta elegible")

			payout := &models.CalculatedPayout{
				Account: accountID,
				Amount:  rewardAmountDecimal.StringFixed(7),
				Paid:    false,
			}
			payouts = append(payouts, payout)
		}
	} else {
		logrus.WithFields(logrus.Fields{
			"program_id":             program.ProgramID,
			"total_eligible_balance": totalEligibleBalanceDecimal.String(),
			"cycle_payout_amount":    currentCyclePayoutAmount.String(),
		}).Warn("No se generaron pagos porque el balance total elegible o el monto de recompensa del ciclo es cero o menor.")
		for accountID, accInfo := range eligibleAccountInfos { // Iterar sobre eligibleAccountInfos
			skippedDetails = append(skippedDetails, models.CalculationSkippedDetail{
				AccountID:       accountID,
				ProgramID:       program.ProgramID,
				Reason:          "NO_REWARD_OR_NO_ELIGIBLE_BALANCE",
				OriginalBalance: accInfo.TargetBalanceDecimal.String(), // Usar TargetBalanceDecimal
				Details:         fmt.Sprintf("Total Eligible Balance: %s, Cycle Reward: %s", totalEligibleBalanceDecimal.String(), currentCyclePayoutAmount.String()),
			})
		}
	}

	logrus.WithFields(logrus.Fields{
		"program_id":             program.ProgramID,
		"total_eligible_balance": totalEligibleBalanceDecimal.String(),
		"cycle_payout_amount":    currentCyclePayoutAmount.String(),
		"eligible_accounts":      len(eligibleAccountInfos),
		"payouts_generated":      len(payouts),
		"skipped_in_calc":        len(skippedDetails),
	}).Info("Cálculo de recompensas para cuentas elegibles completado")
	return payouts, skippedDetails, len(eligibleAccountInfos)
}

// fetchLiquidityPoolShareBalances fetches balances of liquidity pool shares for participants.
// TODO: Esta función también necesita ser actualizada para devolver map[string]models.AccountBalancesInfo
func (c *Calculator) fetchLiquidityPoolShareBalances(lpConfig models.LiquidityProgramConfig) (map[string]models.AccountBalancesInfo, error) {
	balancesInfo := make(map[string]models.AccountBalancesInfo)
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

	logrus.WithField("pool_id", poolID).Info("Fetching liquidity pool share balances (for AccountBalancesInfo)")

	// Loop through pages of accounts
	pageCount := 0
	for {
		pageCount++
		logrus.WithFields(logrus.Fields{
			"pool_id": poolID, "page": pageCount, "cursor": accountsRequest.Cursor,
		}).Trace("Fetching page of LP share balances")

		resp, err := client.Accounts(accountsRequest)
		if err != nil {
			hErr := horizonclient.GetError(err)
			if hErr != nil {
				logrus.WithFields(logrus.Fields{
					"pool_id": poolID, "page": pageCount, "status": hErr.Problem.Status, "detail": hErr.Problem.Detail,
				}).Error("Horizon error fetching accounts page for LP shares")
			}
			return nil, fmt.Errorf("error fetching accounts page %d for LP shares from Horizon: %w", pageCount, err)
		}

		logrus.WithFields(logrus.Fields{
			"pool_id": poolID, "page": pageCount, "records_in_page": len(resp.Embedded.Records),
		}).Trace("Processing LP share balances from page")

		for _, accountRecord := range resp.Embedded.Records { // accountRecord es horizonclient.Account
			var lpShareBalanceStr string
			foundLPShares := false
			for _, b := range accountRecord.Balances { // b es horizon.Balance (asumiendo que el compilador estaba en lo cierto sobre el tipo de accountRecord.Balances)
				// El tipo de asset para participaciones de LP es "liquidity_pool_shares"
				// y debemos comparar LiquidityPoolID con el poolID que estamos buscando.
				// Nota: horizon.Balance tiene LiquidityPoolID, mientras que horizonclient.Balance tiene LiquidityPoolId. -> El compilador indica que es LiquidityPoolId para horizon.Balance
				// Asumimos que accountRecord.Balances es []horizon.Balance según el cambio en models.go
				if b.Type == "liquidity_pool_shares" && b.LiquidityPoolId == poolID { // Corregido a LiquidityPoolId
					lpShareBalanceStr = b.Balance
					foundLPShares = true
					break
				}
			}

			if foundLPShares {
				lpShareDecimal, errConv := decimal.NewFromString(lpShareBalanceStr)
				if errConv != nil {
					logrus.WithError(errConv).WithFields(logrus.Fields{
						"account": accountRecord.AccountID, "lp_shares_str": lpShareBalanceStr, "pool_id": poolID,
					}).Warn("fetchLiquidityPoolShareBalances: Failed to parse LP share balance string to decimal, skipping account for this LP.")
					continue
				}

				balancesInfo[accountRecord.AccountID] = models.AccountBalancesInfo{
					TargetBalanceDecimal: lpShareDecimal,
					AllHorizonBalances:   accountRecord.Balances, // Asumiendo que accountRecord.Balances es []horizon.Balance
				}
				logrus.WithFields(logrus.Fields{
					"pool_id": poolID, "account": accountRecord.AccountID, "lp_shares": lpShareDecimal.String(),
				}).Trace("Stored AccountBalancesInfo for LP participant")
			} else {
				// Esto no debería ocurrir si la consulta a Horizon por LiquidityPool es correcta,
				// ya que solo debería devolver cuentas que tienen participaciones en ese LP.
				logrus.WithFields(logrus.Fields{
					"pool_id": poolID, "account": accountRecord.AccountID,
				}).Warn("LP shares not found for account in records, though account was returned by LP query.")
			}
		}

		if len(resp.Embedded.Records) == 0 {
			logrus.WithFields(logrus.Fields{
				"pool_id": poolID, "page": pageCount,
			}).Debug("No records in this page for LP shares, ending pagination.")
			break
		}

		if resp.Links.Next.Href == "" {
			logrus.WithFields(logrus.Fields{
				"pool_id": poolID, "page": pageCount,
			}).Debug("No next page link for LP shares, ending pagination.")
			break
		}
		accountsRequest.Cursor = resp.Embedded.Records[len(resp.Embedded.Records)-1].PagingToken()
		logrus.WithFields(logrus.Fields{
			"pool_id": poolID, "next_page_cursor": accountsRequest.Cursor,
		}).Trace("Preparing for next page of LP shares.")
	}

	logrus.WithFields(logrus.Fields{
		"pool_id":        poolID,
		"accounts_found": len(balancesInfo),
	}).Info("Finished fetching LP share balances (for AccountBalancesInfo)")

	return balancesInfo, nil
}

// La función checkTrustline original ha sido eliminada ya que la lógica optimizada
// ahora está integrada en calculateRewardsFromBalances usando AllHorizonBalances.
