// models.go - Estructuras de datos principales para el sistema de recompensas Stellar
// Comentarios en español para claridad según las reglas
package models

import (
	"errors"

	"github.com/shopspring/decimal"
	"github.com/stellar/go/protocols/horizon" // Cambiado de clients/horizonclient
	"github.com/stellar/go/txnbuild"
)

// Asset representa un asset de Stellar
// Estructura compatible con config.json
// "issuer" vacío para XLM nativo
type Asset struct {
	Code   string `json:"code"`
	Issuer string `json:"issuer"`
}

// ToAsset convierte la estructura interna Asset a txnbuild.Asset
func (a Asset) ToAsset() txnbuild.Asset {
	if a.Issuer == "" || a.Code == "XLM" {
		return txnbuild.NativeAsset{}
	}
	return txnbuild.CreditAsset{Code: a.Code, Issuer: a.Issuer}
}

// LiquidityProgramConfig define la configuración para recompensas de LP
type LiquidityProgramConfig struct {
	Enabled    bool    `json:"enabled"`
	// MinLPBalance string  `json:"min_lp_balance"` // Removed as per user feedback
	PoolID     string  `json:"pool_id"`
	PoolAssets []Asset `json:"pool_assets"`
}

// HoldingProgramConfig define la configuración para recompensas de holders
type HoldingProgramConfig struct {
	Enabled      bool `json:"enabled"`
	// MinBalance   int  `json:"min_balance"` // Removed as per user feedback
	DurationDays int  `json:"duration_days"` // Retained as it's a different concept
}

// RewardProgram representa un programa de recompensas individual
// Incluye campos para control de cálculo y pago, y manejo seguro de claves
// Usamos string para cantidades de alta precisión
// Comentarios en español para claridad
// DistributionAccountSecretKey nunca debe serializarse ni persistirse
// LastCalculationTime y LastPayoutTime son timestamps Unix
// Type permite distinguir entre "holding" y "liquidity"
type RewardProgram struct {
	ProgramID                    string                 `json:"program_id"`
	ProjectName                  string                 `json:"project_name"`
	Type                         string                 `json:"type"` // "holding" o "liquidity"
	TargetAsset                  *Asset                 `json:"target_asset,omitempty"`
	RewardAsset                  Asset                  `json:"reward_asset"`
	DistributionAccountPublicKey string                 `json:"distribution_account_public_key"`
	DistributionAccountSecretKey string                 `json:"distribution_account_secret_key"` // Load from config.json as requested
	IsActive                     bool                   `json:"is_active"`
	PayoutFrequency              string                 `json:"payout_frequency"`
	Memo                         string                 `json:"memo"`
	// TotalRewardAmountPerPayout   string                 `json:"total_reward_amount_per_payout"` // Removed, will be calculated
	ProgramWeight                float64                `json:"program_weight"`                   // Weight for allocation within its group (LP/Holder)
	RewardPoolAmount             string                 `json:"reward_pool_amount"`             // This might represent a cap or be deprecated if TotalDaily is used
	LastCalculationTime          int64                  `json:"-"` // Timestamp del último cálculo
	LastPayoutTime               int64                  `json:"-"` // Timestamp del último pago
	ExcludedAccounts             []string               `json:"excluded_accounts,omitempty"` // Lista de cuentas a excluir de recompensas
	LiquidityProgram             LiquidityProgramConfig `json:"liquidity_program"`
	HoldingProgram               HoldingProgramConfig   `json:"holding_program"`
}

// Puedes agregar aquí otras estructuras necesarias para payouts, logs, etc.

// StellarExpertAssetInfo represents the asset information from StellarExpert API
type StellarExpertAssetInfo struct {
	Asset          string                  `json:"asset"` // Format: CODE-ISSUER or XLM
	TradedAmount   int64                   `json:"traded_amount"`   // in stroops
	PaymentsAmount int64                   `json:"payments_amount"` // in stroops
	Created        int64                   `json:"created"`         // Unix timestamp
	Supply         int64                   `json:"supply"`          // Total issued supply
	Trustlines     *TrustlinesInfo         `json:"trustlines,omitempty"`
	Trades         int64                   `json:"trades"`
	Payments       int64                   `json:"payments"`
	Domain         string                  `json:"domain,omitempty"`
	TomlInfo       *map[string]interface{} `json:"tomlInfo,omitempty"` // Generic map for TOML info
	Rating         *AssetRatingInfo        `json:"rating,omitempty"`
	PagingToken    string                  `json:"paging_token"`
}

// TrustlinesInfo represents trustline counts for an asset from StellarExpert
type TrustlinesInfo struct {
	Total      int `json:"total"`
	Authorized int `json:"authorized"`
	Funded     int `json:"funded"`
}

// AssetRatingInfo represents the rating details of an asset from StellarExpert
type AssetRatingInfo struct {
	Age        int     `json:"age"`
	Trades     int     `json:"trades"`
	Payments   int     `json:"payments"`
	Trustlines int     `json:"trustlines"`
	Volume7d   int     `json:"volume7d"`
	Interop    int     `json:"interop"`
	Liquidity  int     `json:"liquidity"`
	Average    float64 `json:"average"`
}

// StellarExpertAssetHolder represents an asset holder from StellarExpert API
type StellarExpertAssetHolder struct {
	Account     string `json:"account"`
	Balance     string `json:"balance"` // as string for precision
	PagingToken string `json:"paging_token"`
}

// StellarExpertListApiResponse represents the generic list API response structure from StellarExpert
// This is a generic wrapper for responses that return a list of records.
type StellarExpertListApiResponse struct {
	Links    *Links                               `json:"_links,omitempty"`
	Embedded *EmbeddedStellarExpertAssetInfoRecords `json:"_embedded,omitempty"`
}

// StellarExpertAssetHoldersApiResponse represents the API response for asset holders
type StellarExpertAssetHoldersApiResponse struct {
	Links    *Links                                  `json:"_links,omitempty"`
	Embedded *EmbeddedStellarExpertAssetHolderRecords `json:"_embedded,omitempty"`
}

// Links represents the navigation links in StellarExpert API responses
type Links struct {
	Self *Link `json:"self,omitempty"`
	Prev *Link `json:"prev,omitempty"`
	Next *Link `json:"next,omitempty"`
}

// Link represents a single navigation link
type Link struct {
	Href string `json:"href"`
}

// EmbeddedStellarExpertAssetInfoRecords is a helper for AssetInfo list responses
type EmbeddedStellarExpertAssetInfoRecords struct {
	Records []StellarExpertAssetInfo `json:"records"`
}

// EmbeddedStellarExpertAssetHolderRecords is a helper for AssetHolder list responses
type EmbeddedStellarExpertAssetHolderRecords struct {
	Records []StellarExpertAssetHolder `json:"records"`
}

// --- Horizon API Liquidity Pool Structures ---

// HorizonLiquidityPool represents a single liquidity pool from the Horizon API
type HorizonLiquidityPool struct {
	ID              string               `json:"id"`
	PagingToken     string               `json:"paging_token"`
	FeeBP           int32                `json:"fee_bp"` // Fee in basis points
	Type            string               `json:"type"`
	TotalTrustlines string               `json:"total_trustlines"` // String because Horizon often uses strings for numbers
	TotalShares     string               `json:"total_shares"`     // String
	Reserves        []HorizonPoolReserve `json:"reserves"`
	Links           struct {
		Self struct {
			Href string `json:"href"`
		} `json:"self"`
	} `json:"_links"`
}

// HorizonPoolReserve represents an asset reserve in a liquidity pool
type HorizonPoolReserve struct {
	Asset  string `json:"asset"` // Can be "native" or "credit_alphanum4/credit_alphanum12"
	Amount string `json:"amount"`
}

// HorizonLiquidityPoolsResponse represents the API response for a list of liquidity pools
type HorizonLiquidityPoolsResponse struct {
	Links    Links                                `json:"_links"`
	Embedded EmbeddedHorizonLiquidityPoolsRecords `json:"_embedded"`
}

// EmbeddedHorizonLiquidityPoolsRecords is a helper for liquidity pool list responses
type EmbeddedHorizonLiquidityPoolsRecords struct {
	Records []HorizonLiquidityPool `json:"records"`
}

// --- End Horizon API Liquidity Pool Structures ---

// AccountBalancesInfo contiene información de balance relevante para un participante.
// TargetBalanceDecimal es el balance del activo/LP que califica para el programa, ya convertido a decimal.Decimal.
// AllHorizonBalances es la lista completa de balances de la cuenta según Horizon (usando horizon.Balance),
// usada para verificaciones como la de trustlines para el activo de recompensa.
type AccountBalancesInfo struct {
	TargetBalanceDecimal decimal.Decimal
	AllHorizonBalances   []horizon.Balance // Cambiado a horizon.Balance
}

// CalculatedPayout representa un pago calculado pendiente para un participante
// Usamos string para Amount por precisión
// Comentario: Estructura para almacenar pagos antes de ejecutarlos
// Puedes expandir según necesidades
type CalculatedPayout struct {
	Account string `json:"account"`
	Amount  string `json:"amount"` // Usar string para precisión
	Paid    bool   `json:"paid"`
}

// PayoutsCache almacena los pagos calculados pendientes por programa
// Comentario: Cache en memoria, usar base de datos para persistencia real
type PayoutsCache struct {
	payouts     map[string][]*CalculatedPayout
	pendingTx   map[string]bool
	completedTx map[string]bool
	failedTx    map[string]bool
}

// NewPayoutsCache crea una nueva instancia de cache de pagos
func NewPayoutsCache() *PayoutsCache {
	return &PayoutsCache{
		payouts:     make(map[string][]*CalculatedPayout),
		pendingTx:   make(map[string]bool),
		completedTx: make(map[string]bool),
		failedTx:    make(map[string]bool),
	}
}

// StoreRewards reemplaza los pagos calculados para un programa
func (c *PayoutsCache) StoreRewards(programID string, rewards []*CalculatedPayout) {
	c.payouts[programID] = rewards
}

// GetRewards obtiene los pagos pendientes para un programa
func (c *PayoutsCache) GetRewards(programID string) []*CalculatedPayout {
	return c.payouts[programID]
}

// ClearPayouts elimina los pagos pendientes de un programa
func (c *PayoutsCache) ClearPayouts(programID string) {
	delete(c.payouts, programID)
}

// MarkAsPaid marca un pago como realizado
func (c *PayoutsCache) MarkAsPaid(programID, account string) {
	payouts := c.payouts[programID]
	for _, payout := range payouts {
		if payout.Account == account {
			payout.Paid = true
		}
	}
}

// GetPending retorna las transacciones pendientes de verificación
func (c *PayoutsCache) GetPending() []string {
	var pending []string
	for txHash := range c.pendingTx {
		pending = append(pending, txHash)
	}
	return pending
}

// MarkCompleted marca una transacción como completada exitosamente
func (c *PayoutsCache) MarkCompleted(txHash string) {
	delete(c.pendingTx, txHash)
	c.completedTx[txHash] = true
}

// MarkFailed marca una transacción como fallida
func (c *PayoutsCache) MarkFailed(txHash string) {
	delete(c.pendingTx, txHash)
	c.failedTx[txHash] = true
}

// Error personalizado para tipo de programa no soportado
var ErrUnsupportedProgramType = errors.New("unsupported reward program type")
