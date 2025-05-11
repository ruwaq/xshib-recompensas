package config

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/munay/xshib-rewards-system/models"
	"github.com/sirupsen/logrus"
)

// GroupAllocation defines the percentage allocation for reward groups.
type GroupAllocation struct {
	LPPercentage     string `json:"lp_percentage"`     // Percentage for Liquidity Pool programs (e.g., "70")
	HolderPercentage string `json:"holder_percentage"` // Percentage for Holder programs (e.g., "30")
}

// Config define la estructura de configuración principal del sistema
// Se ha añadido TotalDailyRewardAmount y GroupAllocations
type Config struct {
	Network                string                   `json:"network"`
	HorizonURL             string                   `json:"horizon_url"`
	TotalDailyRewardAmount string                   `json:"total_daily_reward_amount"` // Total XSHIB (or primary reward token) to distribute daily
	GroupAllocations       GroupAllocation          `json:"group_allocations"`
	RewardPrograms         []models.RewardProgram   `json:"reward_programs"`
	LogFilePath            string                   `json:"log_file_path"` // Consider removing if always ./logs
	LogLevel               string                   `json:"log_level"`
	SecretKey              string                   `json:"secret_key"`              // Consider if this is still needed at top level
	DistributionAccounts   []DistributionAccount    `json:"distribution_accounts"` // If managing multiple distinct dist accounts
	APIConfig              APIConfig                `json:"api_config"`              // Example for external API keys
	WebUI                  WebUIConfig              `json:"web_ui"`                  // Example for a web interface
	NotificationConfig     NotificationConfig       `json:"notification_config"`     // Example for notifications
	DBConfig               DatabaseConfig           `json:"database_config"`         // Example for database
	FeatureToggles         map[string]bool          `json:"feature_toggles"`         // For feature flags
	SchedulerSettings      SchedulerConfig          `json:"scheduler_settings"`      // Example for scheduler settings
	Version                string                   `json:"version"`                 // Config version
	LastUpdated            string                   `json:"last_updated"`            // Timestamp of last update
	AdminContacts          []map[string]string      `json:"admin_contacts"`          // List of admin contacts
	GlobalExcludedAccounts []string                 `json:"global_excluded_accounts"`// Accounts excluded from all programs
	AssetDecimalPrecision  map[string]int           `json:"asset_decimal_precision"` // Precision for specific assets
	MaxRetries             int                      `json:"max_retries"`             // Max retries for operations
	RetryDelaySeconds      int                      `json:"retry_delay_seconds"`     // Delay between retries
	TransactionTimeout     int                      `json:"transaction_timeout"`     // Timeout for Stellar transactions
	DefaultMemo            string                   `json:"default_memo"`            // Default memo for transactions
	MinBalanceXLM          string                   `json:"min_balance_xlm"`         // Min XLM balance for accounts
	EnablePreflightChecks  bool                     `json:"enable_preflight_checks"` // Toggle for pre-flight checks
	BurnConfig             BurnConfig               `json:"burn_config"`             // Configuration for token burning
	// Removed LiquidityPoolDefaults and HoldingDefaults as they are per-program now
}

// BurnUnclaimedTokensConfig defines settings for burning unclaimed tokens.
type BurnUnclaimedTokensConfig struct {
	Enabled     bool   `json:"enabled"`
	AssetCode   string `json:"asset_code"`
	AssetIssuer string `json:"asset_issuer"`
}

// DailyBurnConfig defines settings for a recurring daily token burn.
type DailyBurnConfig struct {
	Enabled                        bool   `json:"enabled"`
	AssetCode                      string `json:"asset_code"`
	AssetIssuer                    string `json:"asset_issuer"`
	AmountPerDay                   string `json:"amount_per_day"`
	DistributionAccountPublicKey string `json:"distribution_account_public_key"`
	DistributionAccountSecretKey string `json:"distribution_account_secret_key"` // Consider loading from env
	Memo                           string `json:"memo"`
}

// BurnConfig holds all configurations related to token burning.
type BurnConfig struct {
	BurnWalletAddress    string                    `json:"burn_wallet_address"`
	BurnUnclaimedTokens BurnUnclaimedTokensConfig `json:"burn_unclaimed_tokens"`
	DailyBurn           DailyBurnConfig           `json:"daily_burn"`
}

// DistributionAccount define la configuración para una cuenta de distribución
type DistributionAccount struct {
	PublicKey string `json:"public_key"`
	SecretKey string `json:"secret_key"` // Loaded from env or secure store
	Asset     string `json:"asset"`      // Asset this account distributes
}

// APIConfig para claves de API externas
type APIConfig struct {
	StellarExpertKey string `json:"stellar_expert_key"`
}

// WebUIConfig para configuración de la interfaz web
type WebUIConfig struct {
	Port    int  `json:"port"`
	Enabled bool `json:"enabled"`
}

// NotificationConfig para configuración de notificaciones
type NotificationConfig struct {
	EmailEnabled bool   `json:"email_enabled"`
	SMTPHost     string `json:"smtp_host"`
	SMTPPort     int    `json:"smtp_port"`
	AdminEmail   string `json:"admin_email"`
}

// DatabaseConfig para configuración de la base de datos
type DatabaseConfig struct {
	Type     string `json:"type"` // e.g., "postgres", "sqlite"
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"` // From env or secure store
	DBName   string `json:"dbname"`
}

// SchedulerConfig para configuración del planificador
type SchedulerConfig struct {
	MaxConcurrentJobs int `json:"max_concurrent_jobs"`
}

// LoadConfig carga la configuración desde un archivo JSON
// Esta función ahora es LoadConfigRaw para indicar que no procesa variables de entorno aquí.
func LoadConfigRaw(filePath string) (*Config, error) {
	configFile, err := os.Open(filepath.Clean(filePath))
	if err != nil {
		logrus.WithError(err).WithField("filePath", filePath).Error("Error al abrir archivo de configuración")
		return nil, err
	}
	defer func() {
		if cerr := configFile.Close(); cerr != nil {
			logrus.WithError(cerr).Error("Error al cerrar archivo de configuración")
		}
	}()

	var config Config
	decoder := json.NewDecoder(configFile)
	if err = decoder.Decode(&config); err != nil {
		logrus.WithError(err).Error("Error al decodificar archivo de configuración JSON")
		return nil, err
	}

	// Aquí se podrían aplicar validaciones o valores por defecto si es necesario
	// Por ejemplo, asegurar que los porcentajes de GroupAllocation sumen 100
	// o que TotalDailyRewardAmount sea un número válido.

	return &config, nil
}
