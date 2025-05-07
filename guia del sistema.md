Crear un sistema de recompensas en la red Stellar usando Go es un proyecto muy interesante y útil. Vamos a construir una guía detallada desde cero que te llevará paso a paso, cubriendo desde los conceptos básicos hasta la implementación avanzada, con enfoque en tu requerimiento de configuración JSON, claves secretas seguras, automatización y monitoreo.

Esta guía está diseñada para ser útil tanto si eres principiante en Go o Stellar como si ya tienes experiencia. Documentaremos cada parte del código y explicaremos por qué hacemos las cosas de cierta manera.

Objetivo del Sistema:

Crear una aplicación en Go que lea una configuración desde un archivo JSON, se conecte a la red Stellar (Testnet o Public), identifique participantes elegibles para recompensas (holders de tokens, proveedores de liquidez en pools), calcule las recompensas basadas en la configuración y distribuya automáticamente esas recompensas vía transacciones Stellar, manejando claves secretas de forma segura y registrando la actividad.

Características Clave:

Configuración Flexible: Definir múltiples programas de recompensa independientes en un archivo JSON (config.json).

Tipos de Recompensa: Soportar recompensas para:

Proveedores de Liquidez (LP) en Automated Market Maker (AMM) pools.

Holders de un token específico.

Cálculo Proporcional: Distribuir un monto total de recompensa por ciclo basado en la participación relativa de cada usuario (saldo de token o saldo de LP token).

Automatización: Usar un planificador (scheduler) para ejecutar cálculos y pagos automáticamente.

Seguridad: Cargar claves secretas de distribución desde variables de entorno (.env).

Monitoreo y Logging: Registrar eventos importantes, errores y detalles de las transacciones.

CLI Amigable: Una interfaz básica por línea de comandos para iniciar el sistema y quizás realizar acciones manuales (opcional para empezar, pero buena práctica).

Tecnologías a Utilizar:

Go: El lenguaje de programación.

Stellar Go SDK: Para interactuar con la red Stellar (Horizon client, txnbuild, keypair).

Viper: Para cargar configuración desde JSON y variables de entorno.

godotenv: Para cargar variables de entorno desde un archivo .env.

cron/v3: Un planificador robusto para Go.

logrus: Una biblioteca de logging estructurado.

Guía Detallada: Construyendo el Sistema de Recompensas Stellar en Go

Paso 1: Configuración Inicial del Proyecto Go

Primero, crea un nuevo directorio para tu proyecto e inicializa un módulo Go.

mkdir stellar-rewards-system
cd stellar-rewards-system
go mod init your_module_name # Reemplaza your_module_name por algo como github.com/tu_usuario/stellar-rewards-system


Ahora, instala las dependencias necesarias:

go get github.com/stellar/go/clients/horizonclient \
       github.com/stellar/go/keypair \
       github.com/stellar/go/txnbuild \
       github.com/stellar/go/support/errors \
       github.com/spf13/viper \
       github.com/joho/godotenv \
       github.com/robfig/cron/v3 \
       github.com/sirupsen/logrus
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Bash
IGNORE_WHEN_COPYING_END

Paso 2: Diseño y Creación del Archivo de Configuración JSON

Basándonos en tu ejemplo y refinándolo para mayor claridad e independencia de los programas:

Crea un archivo llamado config.json en la raíz de tu proyecto.

{
  "network": "testnet", // or "public"
  "horizon_url": "https://horizon-testnet.stellar.org/", // or "https://horizon.stellar.org/"
  "reward_programs": [
    {
      "program_id": "xshibt-lp-rewards-testnet", // ID único para el programa
      "project_name": "XSHIBT LP Rewards testnet",
      "reward_asset": {
        "code": "XSHIBT",
        "issuer": "GCDXJRAX7IBGW63GLSR53AZADX53AP2FSMZSWT7BP7BRWGANFEUYPV7X"
      },
      "distribution_account_public_key": "GAYES36VZUWL437CC2IIJ7OUCWYWESEOJ6GITMTCHEF6OOYWIUNBKVXI",
      "is_active": true,
      "calculation_frequency": "@every 5m", // Frecuencia de cálculo (formato cron)
      "payout_frequency": "@every 10m", // Frecuencia de pago (debe ser igual o mayor que calculation_frequency)
      "memo": "XSHIBT-LP-REWARDS-testnet",
      "total_reward_amount_per_payout": "20", // Cantidad TOTAL de reward_asset a distribuir en CADA ciclo de pago de ESTE programa

      "liquidity_program": {
        "enabled": true,
        "min_lp_balance": "1", // Saldo mínimo del LP token para ser elegible
        "pool_assets": [ // Define el pool por sus assets (para encontrar el LP token ID)
           { "code": "XSHIBT", "issuer": "GCDXJRAX7IBGW63GLSR53AZADX53AP2FSMZSWT7BP7BRWGANFEUYPV7X" },
           { "code": "XLM", "issuer": "" } // "" para XLM nativo
        ]
        // No necesitamos pool_hash si usamos pool_assets para encontrar el LP token ID via Horizon
      },
      "holding_program": {
        "enabled": false // Este programa NO es para holding, así que se deshabilita
      }
    },
    {
      "program_id": "xshibt-holding-rewards-testnet", // ID único para el programa
      "project_name": "XSHIBT Holding Rewards testnet",
       "target_asset": { // El asset que los usuarios deben tener para ser elegibles
        "code": "XSHIBT",
        "issuer": "GCDXJRAX7IBGW63GLSR53AZADX53AP2FSMZSWT7BP7BRWGANFEUYPV7X"
      },
      "reward_asset": { // El asset que se distribuye como recompensa
        "code": "XSHIBT",
        "issuer": "GCDXJRAX7IBGW63GLSR53AZADX53AP2FSMZSWT7BP7BRWGANFEUYPV7X"
      },
      "distribution_account_public_key": "GAYES36VZUWL437CC2IIJ7OUCWYWESEOJ6GITMTCHEF6OOYWIUNBKVXI",
      "is_active": true,
      "calculation_frequency": "@every 10m", // Frecuencia de cálculo
      "payout_frequency": "@every 20m", // Frecuencia de pago
      "memo": "XSHIBT-HOLDING-REWARDS-testnet",
      "total_reward_amount_per_payout": "10", // Cantidad TOTAL de reward_asset para ESTE programa/ciclo

      "liquidity_program": {
        "enabled": false // Este programa NO es para LP, así que se deshabilita
      },
      "holding_program": {
        "enabled": true,
        "min_balance": "1" // Saldo mínimo del target_asset para ser elegible
      }
    }
    // Puedes añadir más programas aquí para otros tokens o pools
  ]
}
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Json
IGNORE_WHEN_COPYING_END

Explicación de los Campos de Configuración:

network: Red Stellar a usar ("testnet" o "public").

horizon_url: URL del servidor Horizon para la red especificada.

reward_programs: Un array de objetos, cada uno definiendo un programa de recompensa independiente.

program_id: Un identificador único para este programa. Útil para logging y referenciar.

project_name: Nombre legible del proyecto o programa.

target_asset: (Solo para holding_program) El asset que los usuarios deben poseer.

reward_asset: El asset que se distribuirá como recompensa.

code: Código del asset (ej. "XSHIBT", "XLM").

issuer: Issuer del asset (vacío para XLM nativo).

distribution_account_public_key: Clave pública de la cuenta que enviará las recompensas. Su clave secreta debe estar en las variables de entorno.

is_active: Si true, el programa está habilitado.

calculation_frequency: Frecuencia en formato cron (@every 5m, 0 0 * * * para diario, etc.) para calcular los pagos.

payout_frequency: Frecuencia en formato cron para ejecutar los pagos.

memo: Texto opcional a incluir en las transacciones de pago.

total_reward_amount_per_payout: Cantidad total del reward_asset a distribuir en cada ciclo de pago de este programa. Esta cantidad se dividirá proporcionalmente entre los participantes elegibles.

liquidity_program: Configuración para recompensas de LP.

enabled: Si true, este programa calcula recompensas para LPs.

min_lp_balance: Saldo mínimo requerido del LP token del pool para ser elegible.

pool_assets: Array con los dos assets que componen el pool AMM. Usado para encontrar el Pool ID y el LP token asset.

holding_program: Configuración para recompensas de holders.

enabled: Si true, este programa calcula recompensas para holders del target_asset.

min_balance: Saldo mínimo requerido del target_asset para ser elegible.

Paso 3: Manejo Seguro de Claves Secretas (.env y godotenv)

NUNCA pongas claves secretas directamente en tu código o archivos de configuración públicos. Usaremos variables de entorno.

Crea un archivo llamado .env en la raíz de tu proyecto. Añade .env a tu archivo .gitignore si usas control de versiones.

# Archivo .env - Asegurate de NO subir esto a control de versiones (git)

# Clave secreta para la cuenta de distribución GAYES36VZUWL437CC2IIJ7OUCWYWESEOJ6GITMTCHEF6OOYWIUNBKVXI
# Formato: STELLAR_SECRET_KEY_<CLAVE_PUBLICA_SIN_GUIONES>
STELLAR_SECRET_KEY_GAYES36VZUWL437CC2IIJ7OUCWYWESEOJ6GITMTCHEF6OOYWIUNBKVXI=S...

# Puedes añadir otras claves secretas si tienes múltiples cuentas de distribución
# STELLAR_SECRET_KEY_OTRA_CLAVE_PUBLICA=S...
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Dotenv
IGNORE_WHEN_COPYING_END

Explicación:

Usamos un prefijo (STELLAR_SECRET_KEY_) seguido de la clave pública (sin guiones) para asociar de forma segura la clave secreta con la clave pública que aparece en el config.json.

Paso 4: Estructura de Código y Modelos de Datos

Vamos a organizar el código en varios directorios para mantenerlo limpio.

stellar-rewards-system/
├── .env
├── .gitignore
├── config.json
├── go.mod
├── go.sum
├── main.go
├── config/
│   └── config.go        # Carga y parseo de la configuración
├── env/
│   └── env.go           # Carga de variables de entorno
├── models/
│   └── models.go        # Estructuras de datos compartidas (config, payouts)
├── stellar/
│   ├── client.go        # Inicialización del cliente Horizon
│   └── utils.go         # Funciones de utilidad de Stellar (assets, balances)
├── rewards/
│   ├── calculator.go    # Lógica de cálculo de recompensas
│   └── payout.go        # Lógica de ejecución de pagos
├── scheduler/
│   └── scheduler.go     # Configuración y manejo del planificador
└── logs/               # Directorio para logs (crearemos esto al configurar logging)
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
IGNORE_WHEN_COPYING_END

models/models.go

Define las estructuras de datos que usarás en la aplicación, basadas en tu JSON.

package models

import (
	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/txnbuild"
)

// Asset representa un asset de Stellar
type Asset struct {
	Code   string `json:"code"`
	Issuer string `json:"issuer"` // "" para XLM nativo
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
	Enabled      bool    `json:"enabled"`
	MinLPBalance string  `json:"min_lp_balance"` // Usamos string para manejar alta precisión
	PoolAssets   []Asset `json:"pool_assets"`
	PoolID       string  `json:"-"` // Se rellenará después de encontrar el pool
	LPTokenAsset Asset   `json:"-"` // Se rellenará después de encontrar el pool
}

// HoldingProgramConfig define la configuración para recompensas de holders
type HoldingProgramConfig struct {
	Enabled   bool   `json:"enabled"`
	MinBalance string `json:"min_balance"` // Usamos string para manejar alta precisión
}

// RewardProgramConfig define la configuración para un programa de recompensa individual
type RewardProgramConfig struct {
	ProgramID                     string                   `json:"program_id"`
	ProjectName                   string                   `json:"project_name"`
	TargetAsset                   Asset                    `json:"target_asset"` // Usado por HoldingProgram
	RewardAsset                   Asset                    `json:"reward_asset"`
	DistributionAccountPublicKey  string                   `json:"distribution_account_public_key"`
	IsActive                      bool                     `json:"is_active"`
	CalculationFrequency          string                   `json:"calculation_frequency"` // Formato cron
	PayoutFrequency               string                   `json:"payout_frequency"`      // Formato cron
	Memo                          string                   `json:"memo"`
	TotalRewardAmountPerPayout    string                   `json:"total_reward_amount_per_payout"` // Usamos string para alta precisión

	LiquidityProgram              LiquidityProgramConfig `json:"liquidity_program"`
	HoldingProgram                HoldingProgramConfig   `json:"holding_program"`

	// Campos para almacenar el estado del programa (no en JSON)
	LastCalculationTime int64 `json:"-"` // Timestamp del último cálculo
	LastPayoutTime      int64 `json:"-"` // Timestamp del último pago
}

// Config contiene la configuración global del sistema
type Config struct {
	Network       string                `json:"network"`
	HorizonURL    string                `json:"horizon_url"`
	RewardPrograms []*RewardProgramConfig `json:"reward_programs"`
}

// CalculatedPayout representa un pago individual calculado
type CalculatedPayout struct {
	RecipientAddress string
	Amount           string // Usamos string para alta precisión
	Asset            txnbuild.Asset
	ProgramID        string // A qué programa de recompensa pertenece
	Memo             string
	// Otros campos de estado si es necesario (ej. IsPaid bool, TransactionID string)
}

// PayoutsCache simple mapa para almacenar pagos calculados pendientes
// En un sistema de prod, esto debería ser una DB
type PayoutsCache struct {
	Data map[string][]*CalculatedPayout // program_id -> []*CalculatedPayout
}

func NewPayoutsCache() *PayoutsCache {
	return &PayoutsCache{
		Data: make(map[string][]*CalculatedPayout),
	}
}

func (c *PayoutsCache) AddPayouts(programID string, payouts []*CalculatedPayout) {
	c.Data[programID] = append(c.Data[programID], payouts...)
}

func (c *PayoutsCache) GetPayouts(programID string) []*CalculatedPayout {
	return c.Data[programID]
}

func (c *PayoutsCache) ClearPayouts(programID string) {
	delete(c.Data, programID)
}

// HorizonClientGetter es una interfaz para obtener el cliente Horizon
type HorizonClientGetter interface {
	GetClient() horizonclient.ClientInterface // Usamos interfaz para facilitar testing
	GetNetworkPassphrase() string
}
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Go
IGNORE_WHEN_COPYING_END

Paso 5: Cargar Configuración y Variables de Entorno

env/env.go

package env

import (
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
	"github.com/sirupsen/logrus"
)

// LoadEnv carga las variables de entorno, incluyendo desde un archivo .env si existe.
func LoadEnv() {
	// godotenv.Load() carga .env si existe, pero no falla si no.
	err := godotenv.Load()
	if err != nil && !os.IsNotExist(err) {
		// Solo loggear si es un error diferente a "archivo no encontrado"
		logrus.WithError(err).Warn("No se pudo cargar el archivo .env")
	} else if err == nil {
		logrus.Info("Archivo .env cargado exitosamente")
	}
}

// GetSecretKey obtiene la clave secreta asociada a una clave pública desde las variables de entorno.
// Espera el formato: STELLAR_SECRET_KEY_<CLAVE_PUBLICA_SIN_GUIONES>=S...
func GetSecretKey(publicKey string) (string, error) {
	envVarName := fmt.Sprintf("STELLAR_SECRET_KEY_%s", strings.ReplaceAll(publicKey, " ", ""))
	secretKey := os.Getenv(envVarName)
	if secretKey == "" {
		return "", fmt.Errorf("clave secreta para %s (%s) no encontrada en variables de entorno", publicKey, envVarName)
	}
	return secretKey, nil
}
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Go
IGNORE_WHEN_COPYING_END

config/config.go

package config

import (
	"fmt"
	"strings"

	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"stellar-rewards-system/models" // Asegúrate de que your_module_name sea correcto
)

// LoadConfig carga la configuración desde config.json
func LoadConfig() (*models.Config, error) {
	viper.SetConfigName("config") // Nombre del archivo de configuración (sin extensión)
	viper.SetConfigType("json")   // Tipo de configuración
	viper.AddConfigPath(".")      // Buscar en el directorio actual

	if err := viper.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("falló al leer el archivo de configuración: %w", err)
	}

	var cfg models.Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("falló al parsear la configuración: %w", err)
	}

	// Validar y pre-procesar la configuración
	if err := validateAndProcessConfig(&cfg); err != nil {
		return nil, fmt.Errorf("configuración inválida: %w", err)
	}

	logrus.WithField("programs", len(cfg.RewardPrograms)).Info("Configuración cargada exitosamente")

	return &cfg, nil
}

// validateAndProcessConfig realiza validaciones básicas y rellena campos derivados
func validateAndProcessConfig(cfg *models.Config) error {
	if cfg.HorizonURL == "" {
		return fmt.Errorf("horizon_url no puede estar vacío")
	}
	if cfg.Network != "testnet" && cfg.Network != "public" {
		return fmt.Errorf("network debe ser 'testnet' o 'public'")
	}

	if len(cfg.RewardPrograms) == 0 {
		logrus.Warn("No se definieron programas de recompensa en la configuración")
	}

	programIDs := make(map[string]bool)
	for i, program := range cfg.RewardPrograms {
		if program.ProgramID == "" {
			return fmt.Errorf("el programa %d no tiene program_id", i)
		}
		if programIDs[program.ProgramID] {
			return fmt.Errorf("program_id duplicado: %s", program.ProgramID)
		}
		programIDs[program.ProgramID] = true

		if !program.LiquidityProgram.Enabled && !program.HoldingProgram.Enabled {
			return fmt.Errorf("el programa '%s' debe tener al menos liquidity_program o holding_program habilitado", program.ProgramID)
		}
		if program.RewardAsset.Code == "" {
			return fmt.Errorf("el programa '%s' debe especificar reward_asset.code", program.ProgramID)
		}
		// Validar issuer si no es XLM
		if strings.ToUpper(program.RewardAsset.Code) != "XLM" && program.RewardAsset.Issuer == "" {
			return fmt.Errorf("el programa '%s' debe especificar reward_asset.issuer para assets no XLM", program.ProgramID)
		}

		if program.DistributionAccountPublicKey == "" {
			return fmt.Errorf("el programa '%s' debe especificar distribution_account_public_key", program.ProgramID)
		}
		// TODO: Podrías añadir validación de formato de clave pública

		if program.TotalRewardAmountPerPayout == "" {
			return fmt.Errorf("el programa '%s' debe especificar total_reward_amount_per_payout", program.ProgramID)
		}
		// TODO: Podrías añadir validación de formato numérico para cantidades

		// Validación y procesamiento específico de programas
		if program.LiquidityProgram.Enabled {
			if len(program.LiquidityProgram.PoolAssets) != 2 {
				return fmt.Errorf("el programa '%s' (LP) debe especificar exactamete 2 pool_assets", program.ProgramID)
			}
			// Podrías añadir validación para asegurarse de que los pool_assets son válidos
		}

		if program.HoldingProgram.Enabled {
			if program.TargetAsset.Code == "" {
				return fmt.Errorf("el programa '%s' (Holding) debe especificar target_asset.code", program.ProgramID)
			}
			if strings.ToUpper(program.TargetAsset.Code) != "XLM" && program.TargetAsset.Issuer == "" {
				return fmt.Errorf("el programa '%s' (Holding) debe especificar target_asset.issuer para assets no XLM", program.ProgramID)
			}
			if program.MinBalance == "" {
				return fmt.Errorf("el programa '%s' (Holding) debe especificar min_balance", program.ProgramID)
			}
		}

		// Inicializar timestamps de estado
		program.LastCalculationTime = 0
		program.LastPayoutTime = 0

	}
	return nil
}
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Go
IGNORE_WHEN_COPYING_END

Paso 6: Configuración del Cliente Horizon y Utilidades Stellar

stellar/client.go

package stellar

import (
	"sync"

	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/network"
	"github.com/sirupsen/logrus"
)

// HorizonClientWrapper es una estructura para mantener el cliente Horizon y la passhprase de red
type HorizonClientWrapper struct {
	client           horizonclient.ClientInterface
	networkPassphrase string
	mu               sync.Mutex // Para asegurar inicialización segura si se usa como singleton
}

var (
	horizonClient *HorizonClientWrapper
	once          sync.Once
)

// InitHorizonClient inicializa el cliente Horizon y la passphrase de red
func InitHorizonClient(horizonURL string, networkName string) {
	once.Do(func() {
		var passphrase string
		switch networkName {
		case "testnet":
			passphrase = network.TestNetworkPassphrase
		case "public":
			passphrase = network.PublicNetworkPassphrase
		default:
			logrus.Fatalf("Red Stellar desconocida: %s. Debe ser 'testnet' o 'public'", networkName)
		}

		client := horizonclient.DefaultPublicNetClient // Por defecto, se cambia después
		if networkName == "testnet" {
			client = horizonclient.DefaultTestNetClient
		}
		// Permitir override de URL si es necesario
		if horizonURL != "" {
			client = &horizonclient.Client{
				HorizonURL: horizonURL,
			}
		}

		horizonClient = &HorizonClientWrapper{
			client:           client,
			networkPassphrase: passphrase,
		}
		logrus.WithFields(logrus.Fields{
			"horizon_url": horizonClient.client.HorizonURL,
			"network":     networkName,
		}).Info("Cliente Horizon inicializado")
	})
}

// GetClient obtiene la instancia del cliente Horizon
func (h *HorizonClientWrapper) GetClient() horizonclient.ClientInterface {
	if h == nil {
		logrus.Fatal("Horizon client no ha sido inicializado. Llamar InitHorizonClient primero.")
	}
	return h.client
}

// GetNetworkPassphrase obtiene la passphrase de red
func (h *HorizonClientWrapper) GetNetworkPassphrase() string {
	if h == nil {
		logrus.Fatal("Horizon client no ha sido inicializado. Llamar InitHorizonClient primero.")
	}
	return h.networkPassphrase
}

// Implementa la interfaz HorizonClientGetter
func GetHorizonClientGetter() models.HorizonClientGetter {
	return horizonClient
}
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Go
IGNORE_WHEN_COPYING_END

stellar/utils.go

package stellar

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/protocols/horizon"
	"github.com/stellar/go/support/errors"
	"github.com/stellar/go/txnbuild"
)

// AssetToString convierte un Asset a su representación en string "Code:Issuer" o "XLM"
func AssetToString(asset txnbuild.Asset) string {
	if native, ok := asset.(txnbuild.NativeAsset); ok {
		_ = native // Evitar "declared and not used" si no se usa nativo
		return "XLM"
	}
	if credit, ok := asset.(txnbuild.CreditAsset); ok {
		return fmt.Sprintf("%s:%s", credit.Code, credit.Issuer)
	}
	return "Unknown Asset"
}


// ParseAssetFromConfig convierte el struct models.Asset de config a txnbuild.Asset
func ParseAssetFromConfig(asset models.Asset) txnbuild.Asset {
	if asset.Issuer == "" || asset.Code == "XLM" {
		return txnbuild.NativeAsset{}
	}
	return txnbuild.CreditAsset{Code: asset.Code, Issuer: asset.Issuer}
}


// GetAccountBalance obtiene el saldo de un asset para una cuenta.
// Devuelve "0" si la cuenta no existe o no tiene trustline para el asset.
func GetAccountBalance(client horizonclient.ClientInterface, accountID string, asset txnbuild.Asset) (string, error) {
	account, err := client.AccountDetail(horizonclient.AccountRequest{AccountID: accountID})
	if err != nil {
		// Si el error es "Account not found", el saldo es 0. Ignoramos otros errores por ahora.
		if horizonError, ok := err.(*horizonclient.Error); ok && horizonError.Problem.Status == 404 {
			return "0", nil // Account not found, balance is 0
		}
		return "", errors.Wrapf(err, "falló al obtener detalles de la cuenta %s", accountID)
	}

	assetString := AssetToString(asset)
	for _, balance := range account.Balances {
		currentAsset := balance.Asset.To txnbuild.Asset()
		if AssetToString(currentAsset) == assetString {
            // Stellar retorna balances como strings, lo cual es ideal para alta precisión
			return balance.Balance, nil
		}
	}

	// Si la cuenta existe pero no tiene trustline para el asset, el saldo es 0
	return "0", nil
}

// FindLPTokenAssetFromPoolAssets busca el LP token asset para un par de assets dado
func FindLPTokenAssetFromPoolAssets(client horizonclient.ClientInterface, assetA, assetB txnbuild.Asset) (txnbuild.Asset, error) {
	// Horizon no tiene un endpoint directo para buscar LP tokens por assets.
	// La forma común es iterar pools y comparar los assets.
	// Esta implementación es simple y puede necesitar paginación o optimización para muchos pools.

	poolsRequest := horizonclient.LiquidityPoolsRequest{Limit: 100} // Ajustar límite o paginar si hay muchos pools

	page, err := client.LiquidityPools(poolsRequest)
	if err != nil {
		return txnbuild.NativeAsset{}, errors.Wrap(err, "falló al obtener pools de liquidez de Horizon")
	}

	assetAString := AssetToString(assetA)
	assetBString := AssetToString(assetB)

	for _, pool := range page.Embedded.Records {
		poolAssetA := pool.Constituents[0].Asset.To txnbuild.Asset()
		poolAssetB := pool.Constituents[1].Asset.To txnbuild.Asset()

		poolAssetAString := AssetToString(poolAssetA)
		poolAssetBString := AssetToString(poolAssetB)

		// Comparar pares de assets (considerando orden)
		if (poolAssetAString == assetAString && poolAssetBString == assetBString) ||
		   (poolAssetAString == assetBString && poolAssetBString == assetAString) {
			// Encontramos el pool. El ID del pool es el issuer del LP token.
			// El código del LP token es "LP"
			return txnbuild.CreditAsset{Code: "LP", Issuer: pool.ID}, nil
		}
	}

	return txnbuild.NativeAsset{}, fmt.Errorf("no se encontró LP token asset para el par %s/%s", assetAString, assetBString)
}


// ParticipantsFetcher define una interfaz para obtener una lista de posibles participantes
// Implementar esto es la parte compleja de escalar el sistema.
// Para esta guía, implementaremos fetchers básicos usando Horizon.
type ParticipantsFetcher interface {
	FetchParticipants(client horizonclient.ClientInterface) ([]string, error)
}

// HoldingParticipantsFetcher obtiene cuentas que tienen un saldo mínimo del asset target
type HoldingParticipantsFetcher struct {
	TargetAsset models.Asset
	MinBalance  string
}

// FetchParticipants implementa la interfaz para holders.
// Nota: Esto puede no obtener *todas* las cuentas si hay muchas.
// Horizon tiene un endpoint para listar cuentas por asset, ¡usémoslo!
func (f *HoldingParticipantsFetcher) FetchParticipants(client horizonclient.ClientInterface) ([]string, error) {
	participants := []string{}
	assetHorizon := horizon.Asset{
		Type: assetType(f.TargetAsset),
		Code: f.TargetAsset.Code,
		Issuer: f.TargetAsset.Issuer,
	}

	// El endpoint /accounts acepta un parámetro 'asset' para filtrar por holders
	// https://developers.stellar.org/api/aggregations/accounts/list
	// Ojo: La documentación parece desactualizada en cuanto a 'asset' query param.
	// El endpoint /accounts?asset=<code>:<issuer> parece funcionar.
	// Pero ¿cómo filtrar por *min_balance* en la misma query? No se puede.
	// Opción 1: Fetch all accounts with the asset and filter locally (feasible for moderate #holders, bad for huge #).
	// Opción 2: Use a database to track holders and update via streaming.
	// Opción 3: Scan ledgers (more complex).
	// Opción 4 (Para este guía simple): Fetch a reasonable number of accounts holding the asset and filter.

	// Opción 4 Simplificada: Usar accounts?asset=...
	// Construir el string de asset para el query param
	assetParam := f.TargetAsset.Code
	if f.TargetAsset.Issuer != "" {
		assetParam = fmt.Sprintf("%s:%s", f.TargetAsset.Code, f.TargetAsset.Issuer)
	}
	if strings.ToUpper(f.TargetAsset.Code) == "XLM" {
		assetParam = "native" // Para XLM nativo
	}


	req := horizonclient.AccountRequest{
		Asset: assetHorizon, // Usar el struct de horizon para el query param 'asset'
		Limit: 200, // Límite máximo por página
	}

	// Paginar resultados
	for {
		page, err := client.Accounts(req)
		if err != nil {
			return nil, errors.Wrap(err, "falló al obtener cuentas por asset")
		}

		for _, account := range page.Embedded.Records {
			// Para cada cuenta, obtener el balance específico del target asset
			balance, err := GetAccountBalance(client, account.AccountID, f.TargetAsset.ToAsset())
			if err != nil {
				// Loggear error y continuar, no queremos fallar todo por una cuenta
				logrus.WithFields(logrus.Fields{"account": account.AccountID, "asset": AssetToString(f.TargetAsset.ToAsset()), "error": err}).Warn("No se pudo obtener balance para cuenta y asset")
				continue
			}

			// Convertir balances a float64 para comparación con min_balance
			// TODO: Usar big.Float para precisión perfecta
			balanceFloat, err := strconv.ParseFloat(balance, 64)
			if err != nil {
				logrus.WithFields(logrus.Fields{"account": account.AccountID, "balance": balance, "error": err}).Warn("No se pudo parsear balance a float")
				continue
			}
			minBalanceFloat, err := strconv.ParseFloat(f.MinBalance, 64)
			if err != nil {
				logrus.WithFields(logrus.Fields{"min_balance": f.MinBalance, "error": err}).Error("No se pudo parsear min_balance a float. Configuración inválida?")
				return nil, errors.Wrap(err, "min_balance inválido en configuración")
			}

			if balanceFloat >= minBalanceFloat {
				participants = append(participants, account.AccountID)
			}
		}

		// Comprobar si hay más páginas
		if len(page.Embedded.Records) < req.Limit {
			break // No more pages
		}
		req.Cursor = page.PagingToken() // Usar el token de paginación para la próxima request
	}


	return participants, nil
}


// LPParticipantsFetcher obtiene cuentas que tienen un saldo mínimo del LP token de un pool
type LPParticipantsFetcher struct {
	LPTokenAsset models.Asset // Ya debe estar resuelto a un asset concreto
	MinLPBalance string
}

// FetchParticipants implementa la interfaz para LPs.
// Similar a HoldingParticipantsFetcher, usa el endpoint /accounts filtrando por el LP asset.
func (f *LPParticipantsFetcher) FetchParticipants(client horizonclient.ClientInterface) ([]string, error) {
	participants := []string{}

    assetHorizon := horizon.Asset{
		Type: assetType(f.LPTokenAsset),
		Code: f.LPTokenAsset.Code,
		Issuer: f.LPTokenAsset.Issuer,
	}

	req := horizonclient.AccountRequest{
		Asset: assetHorizon,
		Limit: 200, // Límite máximo por página
	}

	// Paginar resultados
	for {
		page, err := client.Accounts(req)
		if err != nil {
			return nil, errors.Wrap(err, "falló al obtener cuentas por LP asset")
		}

		for _, account := range page.Embedded.Records {
			// Para cada cuenta, obtener el balance específico del LP token asset
			balance, err := GetAccountBalance(client, account.AccountID, f.LPTokenAsset.ToAsset())
			if err != nil {
				// Loggear error y continuar
				logrus.WithFields(logrus.Fields{"account": account.AccountID, "asset": AssetToString(f.LPTokenAsset.ToAsset()), "error": err}).Warn("No se pudo obtener balance para cuenta y LP asset")
				continue
			}

			// Convertir balances a float64 para comparación con min_lp_balance
			// TODO: Usar big.Float
			balanceFloat, err := strconv.ParseFloat(balance, 64)
			if err != nil {
				logrus.WithFields(logrus.Fields{"account": account.AccountID, "balance": balance, "error": err}).Warn("No se pudo parsear balance LP a float")
				continue
			}
			minBalanceFloat, err := strconv.ParseFloat(f.MinLPBalance, 64)
			if err != nil {
				logrus.WithFields(logrus.Fields{"min_lp_balance": f.MinLPBalance, "error": err}).Error("No se pudo parsear min_lp_balance a float. Configuración inválida?")
				return nil, errors.Wrap(err, "min_lp_balance inválido en configuración")
			}


			if balanceFloat >= minBalanceFloat {
				participants = append(participants, account.AccountID)
			}
		}

		// Comprobar si hay más páginas
		if len(page.Embedded.Records) < req.Limit {
			break // No more pages
		}
		req.Cursor = page.PagingToken() // Usar el token de paginación para la próxima request
	}

	return participants, nil
}

// assetType helper para determinar el tipo de asset para queries Horizon
func assetType(asset models.Asset) string {
	if strings.ToUpper(asset.Code) == "XLM" || asset.Issuer == "" {
		return "native"
	}
	// Horizon usa "credit_alphanum4" o "credit_alphanum12", pero el query param 'asset'
	// parece aceptar solo 'code:issuer' o 'native'.
	// Al usar el struct horizon.Asset, el SDK lo maneja internamente.
	return "credit_alphanum" // Placeholder - el SDK determina el tipo exacto
}
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Go
IGNORE_WHEN_COPYING_END

Nota sobre ParticipantsFetcher: La forma más escalable de encontrar todos los holders de un asset o LP token en Stellar es escanear ledgers o usar una base de datos que siga las transacciones. El enfoque de usar accounts?asset=... es más simple para empezar y funciona bien para un número moderado de holders, pero puede no ser exhaustivo para millones de holders. Para sistemas de producción, considera implementar una estrategia más robusta para descubrir y mantener la lista de participantes elegibles.

Paso 7: Implementación de la Lógica de Cálculo de Recompensas

rewards/calculator.go

package rewards

import (
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/shopspring/decimal" // Usar decimal para cálculos precisos
	"github.com/sirupsen/logrus"
	"stellar-rewards-system/models"
	"stellar-rewards-system/stellar"
)

// Calculator es el servicio que calcula las recompensas
type Calculator struct {
	Config *models.Config
	HorizonClientGetter models.HorizonClientGetter
	PayoutsCache *models.PayoutsCache
	// Mutex para sincronización si múltiples cálculos corren en paralelo (poco probable con cron, pero buena práctica)
	mu sync.Mutex
}

func NewCalculator(cfg *models.Config, hcg models.HorizonClientGetter, pc *models.PayoutsCache) *Calculator {
	return &Calculator{
		Config: cfg,
		HorizonClientGetter: hcg,
		PayoutsCache: pc,
	}
}

// CalculateRewards calcula las recompensas para todos los programas activos.
// Retorna un mapa de programID a una lista de payouts calculados.
func (c *Calculator) CalculateRewards() {
	c.mu.Lock()
	defer c.mu.Unlock()

	logrus.Info("Iniciando ciclo de cálculo de recompensas...")

	horizonClient := c.HorizonClientGetter.GetClient()

	for _, program := range c.Config.RewardPrograms {
		if !program.IsActive {
			logrus.WithField("program_id", program.ProgramID).Info("Programa inactivo, saltando cálculo.")
			continue
		}

		logrus.WithField("program_id", program.ProgramID).Info("Calculando recompensas para el programa.")

		var fetcher stellar.ParticipantsFetcher
		var assetEligible string // Para logging
		var minEligibleBalanceStr string // Para logging
		var totalEligibleAmount decimal.Decimal // Total sumatoria de saldos elegibles

		if program.LiquidityProgram.Enabled {
			// 1. Encontrar el LP Token Asset
			assetA := stellar.ParseAssetFromConfig(program.LiquidityProgram.PoolAssets[0])
			assetB := stellar.ParseAssetFromConfig(program.LiquidityProgram.PoolAssets[1])
			lpTokenAsset, err := stellar.FindLPTokenAssetFromPoolAssets(horizonClient, assetA, assetB)
			if err != nil {
				logrus.WithFields(logrus.Fields{
					"program_id": program.ProgramID,
					"assets":     fmt.Sprintf("%s/%s", stellar.AssetToString(assetA), stellar.AssetToString(assetB)),
					"error":      err,
				}).Error("No se pudo encontrar LP token asset para el pool. Saltando programa.")
				continue
			}
			// Actualizar el struct de config con el LP token asset encontrado para futuras referencias
			program.LiquidityProgram.LPTokenAsset = models.Asset{Code: lpTokenAsset.(txnbuild.CreditAsset).Code, Issuer: lpTokenAsset.(txnbuild.CreditAsset).Issuer}

			fetcher = &stellar.LPParticipantsFetcher{
				LPTokenAsset: program.LiquidityProgram.LPTokenAsset,
				MinLPBalance: program.LiquidityProgram.MinLPBalance,
			}
			assetEligible = stellar.AssetToString(lpTokenAsset)
			minEligibleBalanceStr = program.LiquidityProgram.MinLPBalance
			totalEligibleAmount = decimal.Zero // Se calculará después de obtener participantes

		} else if program.HoldingProgram.Enabled {
			fetcher = &stellar.HoldingParticipantsFetcher{
				TargetAsset: program.TargetAsset,
				MinBalance:  program.HoldingProgram.MinBalance,
			}
			assetEligible = stellar.AssetToString(stellar.ParseAssetFromConfig(program.TargetAsset))
			minEligibleBalanceStr = program.HoldingProgram.MinBalance
			totalEligibleAmount = decimal.Zero // Se calculará después de obtener participantes

		} else {
			// Esto no debería pasar si validateAndProcessConfig funciona, pero como seguridad
			logrus.WithField("program_id", program.ProgramID).Error("Programa mal configurado: ni LP ni Holding habilitado. Saltando.")
			continue
		}

		// 2. Obtener participantes elegibles
		participantIDs, err := fetcher.FetchParticipants(horizonClient)
		if err != nil {
			logrus.WithFields(logrus.Fields{"program_id": program.ProgramID, "error": err}).Error("Falló al obtener participantes elegibles. Saltando programa.")
			continue
		}

		if len(participantIDs) == 0 {
			logrus.WithField("program_id", program.ProgramID).Info("No se encontraron participantes elegibles.")
			program.LastCalculationTime = time.Now().Unix()
			c.PayoutsCache.ClearPayouts(program.ProgramID) // Limpiar pagos pendientes si no hay participantes
			continue
		}

		logrus.WithFields(logrus.Fields{
			"program_id":    program.ProgramID,
			"participants":  len(participantIDs),
			"eligible_asset": assetEligible,
			"min_balance": minEligibleBalanceStr,
		}).Info("Participantes elegibles encontrados.")

		// 3. Calcular el saldo total elegible para distribución
		participantBalances := make(map[string]decimal.Decimal)
		for _, accountID := range participantIDs {
			var balanceStr string
			var balanceAsset txnbuild.Asset

			if program.LiquidityProgram.Enabled {
				balanceAsset = stellar.ParseAssetFromConfig(program.LiquidityProgram.LPTokenAsset)
				balanceStr, err = stellar.GetAccountBalance(horizonClient, accountID, balanceAsset)
			} else { // HoldingProgram
				balanceAsset = stellar.ParseAssetFromConfig(program.TargetAsset)
				balanceStr, err = stellar.GetAccountBalance(horizonClient, accountID, balanceAsset)
			}


			if err != nil {
				logrus.WithFields(logrus.Fields{
					"program_id": program.ProgramID,
					"account":    accountID,
					"asset":      stellar.AssetToString(balanceAsset),
					"error":      err,
				}).Warn("No se pudo obtener saldo para participante. Excluyendo del cálculo.")
				continue // Excluir este participante si no se puede obtener el saldo
			}

			balanceDecimal, err := decimal.NewFromString(balanceStr)
			if err != nil {
				logrus.WithFields(logrus.Fields{
					"program_id": program.ProgramID,
					"account":    accountID,
					"balance_str": balanceStr,
					"error":      err,
				}).Warn("No se pudo parsear saldo a decimal para participante. Excluyendo del cálculo.")
				continue // Excluir este participante si el saldo no es válido
			}

			minBalanceDecimal, err := decimal.NewFromString(minEligibleBalanceStr)
			if err != nil {
				// Esto no debería pasar si la validación de config funciona
				logrus.WithFields(logrus.Fields{
					"program_id": program.ProgramID,
					"min_balance_str": minEligibleBalanceStr,
					"error":      err,
				}).Error("No se pudo parsear saldo mínimo a decimal. Configuración inválida?")
				continue
			}


			// Doble check por si fetcher incluyó alguien con saldo < min (por error de fetcher o cambio reciente)
			if balanceDecimal.GreaterThanOrEqual(minBalanceDecimal) {
				participantBalances[accountID] = balanceDecimal
				totalEligibleAmount = totalEligibleAmount.Add(balanceDecimal)
			} else {
				logrus.WithFields(logrus.Fields{
					"program_id": program.ProgramID,
					"account": accountID,
					"balance": balanceStr,
					"min_balance": minEligibleBalanceStr,
				}).Warn("Participante listado por fetcher pero con saldo menor al mínimo. Excluyendo.")
			}

		}

		// Asegurarse de que todavía hay participantes elegibles después de obtener saldos
		if totalEligibleAmount.IsZero() || len(participantBalances) == 0 {
			logrus.WithField("program_id", program.ProgramID).Info("Saldo total elegible es cero o no quedan participantes válidos después de obtener saldos.")
			program.LastCalculationTime = time.Now().Unix()
			c.PayoutsCache.ClearPayouts(program.ProgramID) // Limpiar pagos pendientes
			continue
		}

		logrus.WithFields(logrus.Fields{
			"program_id": program.ProgramID,
			"total_eligible_amount": totalEligibleAmount.String(),
			"num_participants_valid": len(participantBalances),
		}).Info("Saldo total elegible calculado.")


		// 4. Calcular el monto de recompensa por participante
		totalRewardDecimal, err := decimal.NewFromString(program.TotalRewardAmountPerPayout)
		if err != nil {
			logrus.WithFields(logrus.Fields{
				"program_id": program.ProgramID,
				"total_reward_str": program.TotalRewardAmountPerPayout,
				"error":      err,
			}).Error("No se pudo parsear total_reward_amount_per_payout a decimal. Configuración inválida? Saltando programa.")
			continue
		}

		calculatedPayouts := []*models.CalculatedPayout{}
		rewardAsset := stellar.ParseAssetFromConfig(program.RewardAsset)

		for accountID, balance := range participantBalances {
			// Calcular la proporción: balance_participante / total_eligible_amount
			share := balance.Div(totalEligibleAmount)

			// Calcular la recompensa: share * total_reward_amount_per_payout
			rewardAmount := share.Mul(totalRewardDecimal)

			// Opcional: Redondear o truncar el monto a la precisión del asset si es necesario
			// Stellar soporta hasta 7 decimales. Decimal por defecto usa más.
			// rewardAmount = rewardAmount.Truncate(7) // O round si prefieres

			if rewardAmount.IsPositive() {
				calculatedPayouts = append(calculatedPayouts, &models.CalculatedPayout{
					RecipientAddress: accountID,
					Amount:           rewardAmount.String(),
					Asset:            rewardAsset,
					ProgramID:        program.ProgramID,
					Memo:             program.Memo, // Usar el memo del programa
				})
			}
		}

		logrus.WithFields(logrus.Fields{
			"program_id": program.ProgramID,
			"num_payouts": len(calculatedPayouts),
			"total_reward_distributed": totalRewardDecimal.String(),
		}).Info("Cálculo de recompensas completado.")

		// 5. Almacenar los pagos calculados (en cache por ahora)
		// TODO: En un sistema de prod, guardar en DB
		c.PayoutsCache.AddPayouts(program.ProgramID, calculatedPayouts)
		program.LastCalculationTime = time.Now().Unix()

	}

	logrus.Info("Ciclo de cálculo de recompensas finalizado.")
}
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Go
IGNORE_WHEN_COPYING_END

Nota sobre decimal: Usamos la librería github.com/shopspring/decimal para manejar cálculos con alta precisión, lo cual es crucial para las criptomonedas donde las fracciones pequeñas son comunes y los errores de punto flotante estándar (como float64) pueden llevar a imprecisiones.

Paso 8: Implementación de la Lógica de Ejecución de Pagos

rewards/payout.go

package rewards

import (
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/keypair"
	"github.com/stellar/go/support/errors"
	"github.com/stellar/go/txnbuild"
	"github.com/sirupsen/logrus"

	"stellar-rewards-system/env"
	"stellar-rewards-system/models"
	"stellar-rewards-system/stellar"
)

// PayoutExecutor es el servicio que ejecuta los pagos
type PayoutExecutor struct {
	Config *models.Config
	HorizonClientGetter models.HorizonClientGetter
	PayoutsCache *models.PayoutsCache
	// Cache de claves secretas cargadas para evitar recargar por cada pago
	secretKeyCache map[string]*keypair.Full
	cacheMu sync.Mutex // Para el acceso al cache de claves secretas
	// Mutex para asegurar que solo un pago se procese a la vez por programa (o por cuenta distribuidora)
	payoutMu sync.Mutex
}

func NewPayoutExecutor(cfg *models.Config, hcg models.HorizonClientGetter, pc *models.PayoutsCache) *PayoutExecutor {
	return &PayoutExecutor{
		Config: cfg,
		HorizonClientGetter: hcg,
		PayoutsCache: pc,
		secretKeyCache: make(map[string]*keypair.Full),
	}
}

// getSecretKeyFromCache obtiene la clave secreta (keypair) para una clave pública,
// cargándola si no está en cache.
func (p *PayoutExecutor) getSecretKeyFromCache(publicKey string) (*keypair.Full, error) {
	p.cacheMu.Lock()
	defer p.cacheMu.Unlock()

	if kp, ok := p.secretKeyCache[publicKey]; ok {
		return kp, nil
	}

	secret, err := env.GetSecretKey(publicKey)
	if err != nil {
		return nil, errors.Wrapf(err, "no se pudo obtener clave secreta para %s", publicKey)
	}

	kp, err := keypair.ParseFull(secret)
	if err != nil {
		return nil, errors.Wrapf(err, "clave secreta inválida para %s", publicKey)
	}

	p.secretKeyCache[publicKey] = kp
	logrus.WithField("public_key", publicKey).Info("Clave secreta cargada y cacheada.")
	return kp, nil
}


// ExecutePayouts ejecuta los pagos pendientes para todos los programas.
func (p *PayoutExecutor) ExecutePayouts() {
	p.payoutMu.Lock()
	defer p.payoutMu.Unlock()

	logrus.Info("Iniciando ciclo de ejecución de pagos...")

	horizonClient := p.HorizonClientGetter.GetClient()
	networkPassphrase := p.HorizonClientGetter.GetNetworkPassphrase()

	for _, program := range p.Config.RewardPrograms {
		if !program.IsActive {
			logrus.WithField("program_id", program.ProgramID).Info("Programa inactivo, saltando pagos.")
			continue
		}

		// Verificar si hay pagos calculados pendientes para este programa
		payouts := p.PayoutsCache.GetPayouts(program.ProgramID)
		if len(payouts) == 0 {
			logrus.WithField("program_id", program.ProgramID).Info("No hay pagos pendientes para este programa.")
			continue
		}

		logrus.WithFields(logrus.Fields{
			"program_id": program.ProgramID,
			"num_payouts": len(payouts),
		}).Info("Ejecutando pagos para el programa.")

		// Agrupar pagos por cuenta distribuidora y asset de recompensa
		// Una transacción Stellar solo puede tener una cuenta fuente y enviar un tipo de asset
		groupedPayouts := make(map[string]map[string][]*models.CalculatedPayout) // distribution_account -> asset_string -> []*CalculatedPayout

		for _, pmt := range payouts {
			distAccount := program.DistributionAccountPublicKey // Usa la cuenta distribuidora del programa
			assetString := stellar.AssetToString(pmt.Asset)

			if _, ok := groupedPayouts[distAccount]; !ok {
				groupedPayouts[distAccount] = make(map[string][]*models.CalculatedPayout)
			}
			groupedPayouts[distAccount][assetString] = append(groupedPayouts[distAccount][assetString], pmt)
		}

		// Procesar cada grupo de pagos (por cuenta distribuidora y asset)
		for distAccountPK, assetGroups := range groupedPayouts {
			distAccountKP, err := p.getSecretKeyFromCache(distAccountPK)
			if err != nil {
				logrus.WithFields(logrus.Fields{
					"program_id": program.ProgramID,
					"account":    distAccountPK,
					"error":      err,
				}).Error("No se pudo obtener clave secreta para cuenta distribuidora. Saltando pagos para esta cuenta.")
				continue
			}

			// Obtener número de secuencia actual de la cuenta distribuidora
			sourceAccount, err := horizonClient.AccountDetail(horizonclient.AccountRequest{AccountID: distAccountPK})
			if err != nil {
				logrus.WithFields(logrus.Fields{
					"program_id": program.ProgramID,
					"account":    distAccountPK,
					"error":      err,
				}).Error("No se pudo obtener número de secuencia para cuenta distribuidora. Saltando pagos para esta cuenta.")
				continue
			}

			sequenceNumber, err := strconv.ParseUint(sourceAccount.Sequence, 10, 64)
			if err != nil {
				logrus.WithFields(logrus.Fields{
					"program_id": program.ProgramID,
					"account": distAccountPK,
					"sequence": sourceAccount.Sequence,
					"error": err,
				}).Error("No se pudo parsear número de secuencia. Saltando pagos para esta cuenta.")
				continue
			}

			for assetString, payments := range assetGroups {
				logrus.WithFields(logrus.Fields{
					"program_id": program.ProgramID,
					"account":    distAccountPK,
					"asset":      assetString,
					"num_payments": len(payments),
				}).Info("Preparando transacciones de pago.")

				// Batch payments into transactions (max 100 operations per transaction)
				batchSize := 100 // Stellar limit
				for i := 0; i < len(payments); i += batchSize {
					end := i + batchSize
					if end > len(payments) {
						end = len(payments)
					}
					currentBatch := payments[i:end]

					ops := []txnbuild.Operation{}
					for _, payment := range currentBatch {
						amountDecimal, err := strconv.ParseFloat(payment.Amount, 64) // Stellar SDK Payment requires float string
						if err != nil {
							logrus.WithFields(logrus.Fields{
								"program_id": program.ProgramID,
								"recipient": payment.RecipientAddress,
								"amount_str": payment.Amount,
								"error": err,
							}).Error("Error al parsear monto de pago. Saltando este pago.")
							continue // Skip this single payment if amount is invalid
						}

						op := txnbuild.Payment{
							Destination: payment.RecipientAddress,
							Amount:      fmt.Sprintf("%.7f", amountDecimal), // Formato float string con precisión Stellar
							Asset:       payment.Asset,
							// SourceAccount: distAccountPK, // No es necesario si la cuenta fuente de la transacción es distAccountPK
						}
						ops = append(ops, &op)
					}

					if len(ops) == 0 {
						logrus.WithFields(logrus.Fields{
							"program_id": program.ProgramID,
							"account": distAccountPK,
							"asset": assetString,
						}).Warn("Lote de pagos vacío después de filtrar errores.")
						continue
					}


					// Build the transaction
					tx, err := txnbuild.NewTransaction(
						txnbuild.TransactionParams{
							SourceAccount:        &txnbuild.SimpleAccount{AccountID: distAccountPK, Sequence: sequenceNumber + 1},
							Operations:           ops,
							BaseFee:              horizonClient.BaseFee, // Obtener fee base de Horizon
							Timebounds:           txnbuild.NewTimeout(300), // 5 minutos de timeout
							Network:              networkPassphrase,
						},
					)
					if err != nil {
						logrus.WithFields(logrus.Fields{
							"program_id": program.ProgramID,
							"account":    distAccountPK,
							"asset":      assetString,
							"batch_start": i,
							"error":      err,
						}).Error("Falló al construir transacción. Saltando lote.")
						sequenceNumber++ // Incrementar secuencia incluso si falla la construcción para no bloquear
						continue
					}

					// Sign the transaction
					signedTx, err := tx.Sign(distAccountKP)
					if err != nil {
						logrus.WithFields(logrus.Fields{
							"program_id": program.ProgramID,
							"account":    distAccountPK,
							"asset":      assetString,
							"batch_start": i,
							"error":      err,
						}).Error("Falló al firmar transacción. Saltando lote.")
						sequenceNumber++
						continue
					}

					// Submit the transaction
					txe, err := signedTx.Base64()
					if err != nil {
						logrus.WithFields(logrus.Fields{
							"program_id": program.ProgramID,
							"account":    distAccountPK,
							"asset":      assetString,
							"batch_start": i,
							"error":      err,
						}).Error("Falló al serializar transacción. Saltando lote.")
						sequenceNumber++
						continue
					}

					logrus.WithFields(logrus.Fields{
						"program_id": program.ProgramID,
						"account":    distAccountPK,
						"asset":      assetString,
						"batch_start": i,
						"num_ops": len(ops),
					}).Info("Enviando transacción a Horizon.")

					submitResponse, err := horizonClient.SubmitTransaction(txe)
					if err != nil {
						logrus.WithFields(logrus.Fields{
							"program_id": program.ProgramID,
							"account":    distAccountPK,
							"asset":      assetString,
							"batch_start": i,
							"error":      err,
							"horizon_response": fmt.Sprintf("%+v", err), // Loggear la respuesta completa de Horizon si es un error de Horizon
						}).Error("Falló al enviar transacción a Horizon.")
						// TODO: Implementar lógica de reintento o manejo de errores específicos (ej. op_no_trust, tx_bad_seq)
					} else {
						logrus.WithFields(logrus.Fields{
							"program_id": program.ProgramID,
							"account":    distAccountPK,
							"asset":      assetString,
							"batch_start": i,
							"tx_hash":    submitResponse.Hash,
						}).Info("Transacción de pago enviada exitosamente.")
						// TODO: Marcar estos pagos como "pagados" en un sistema de estado persistente
					}

					sequenceNumber++ // Incrementar secuencia para la siguiente transacción

				} // End batch loop
			} // End asset group loop

			// Después de intentar procesar todos los lotes para esta cuenta distribuidora y programa,
			// limpiar los pagos de la cache para este programa.
			// NOTA: Esto es simplista. En prod, solo deberías limpiar pagos que *sabes* que fueron exitosos.
			p.PayoutsCache.ClearPayouts(program.ProgramID)
			program.LastPayoutTime = time.Now().Unix()
			logrus.WithField("program_id", program.ProgramID).Info("Pagos pendientes para el programa procesados (cache limpiada).")

		} // End distribution account group loop
	} // End program loop

	logrus.Info("Ciclo de ejecución de pagos finalizado.")
}
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Go
IGNORE_WHEN_COPYING_END

Paso 9: Implementación del Planificador (Scheduler)

scheduler/scheduler.go

package scheduler

import (
	"fmt"
	"sync"

	"github.com/robfig/cron/v3"
	"github.com/sirupsen/logrus"
	"stellar-rewards-system/models"
)

// Scheduler gestiona las tareas planificadas para cada programa de recompensa.
type Scheduler struct {
	cron *cron.Cron
	// Mapas para mantener referencias a las entradas de cron por programID
	calculationEntries map[string]cron.EntryID
	payoutEntries map[string]cron.EntryID
	// Mutex para proteger el acceso a los mapas de entries
	mu sync.Mutex
}

func NewScheduler() *Scheduler {
	// cron.WithSeconds() permite usar segundos en la sintaxis cron si es necesario
	c := cron.New(cron.WithSeconds())
	c.Start() // Iniciar el planificador inmediatamente
	logrus.Info("Planificador Cron iniciado.")

	return &Scheduler{
		cron: c,
		calculationEntries: make(map[string]cron.EntryID),
		payoutEntries: make(map[string]cron.EntryID),
	}
}

// ScheduleProgram añade las tareas de cálculo y pago para un programa
func (s *Scheduler) ScheduleProgram(program *models.RewardProgramConfig, calculatorFunc func(), payoutFunc func()) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	logrus.WithField("program_id", program.ProgramID).Info("Planificando tareas para el programa.")

	// Programar cálculo
	if program.CalculationFrequency != "" && (program.LiquidityProgram.Enabled || program.HoldingProgram.Enabled) {
		calcID, err := s.cron.AddFunc(program.CalculationFrequency, func() {
			logrus.WithField("program_id", program.ProgramID).Info("Disparando tarea de cálculo.")
			calculatorFunc()
			logrus.WithField("program_id", program.ProgramID).Info("Tarea de cálculo completada.")
		})
		if err != nil {
			return fmt.Errorf("falló al planificar cálculo para '%s': %w", program.ProgramID, err)
		}
		s.calculationEntries[program.ProgramID] = calcID
		logrus.WithFields(logrus.Fields{
			"program_id": program.ProgramID,
			"frequency": program.CalculationFrequency,
		}).Info("Tarea de cálculo planificada.")
	} else {
		logrus.WithField("program_id", program.ProgramID).Warn("Cálculo no planificado: frecuencia vacía o programa no tiene LP/Holding habilitado.")
	}


	// Programar pago
	if program.PayoutFrequency != "" && (program.LiquidityProgram.Enabled || program.HoldingProgram.Enabled) {
		payoutID, err := s.cron.AddFunc(program.PayoutFrequency, func() {
			logrus.WithField("program_id", program.ProgramID).Info("Disparando tarea de pago.")
			payoutFunc()
			logrus.WithField("program_id", program.ProgramID).Info("Tarea de pago completada.")
		})
		if err != nil {
			return fmt.Errorf("falló al planificar pago para '%s': %w", program.ProgramID, err)
		}
		s.payoutEntries[program.ProgramID] = payoutID
		logrus.WithFields(logrus.Fields{
			"program_id": program.ProgramID,
			"frequency": program.PayoutFrequency,
		}).Info("Tarea de pago planificada.")
	} else {
		logrus.WithField("program_id", program.ProgramID).Warn("Pago no planificado: frecuencia vacía o programa no tiene LP/Holding habilitado.")
	}


	return nil
}

// Stop detiene el planificador
func (s *Scheduler) Stop() {
	s.cron.Stop()
	logrus.Info("Planificador Cron detenido.")
}

// GetEntries lista las tareas planificadas activas
func (s *Scheduler) GetEntries() []cron.Entry {
	return s.cron.Entries()
}
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Go
IGNORE_WHEN_COPYING_END

Paso 10: Configuración de Logging

Configura logrus para que escriba en un archivo y en la consola.

En main.go (o en una función de inicialización separada), añade:

// setupLogging configura logrus para escribir en stdout y un archivo.
func setupLogging() {
	logrus.SetOutput(os.Stdout) // Salida por defecto a consola

	// Crear directorio de logs si no existe
	logDir := "./logs"
	if _, err := os.Stat(logDir); os.IsNotExist(err) {
		err := os.Mkdir(logDir, 0755)
		if err != nil {
			logrus.WithError(err).Fatal("Falló al crear directorio de logs")
		}
	}

	// Abrir/crear archivo de log. Usar O_APPEND para no sobreescribir.
	logFile, err := os.OpenFile(fmt.Sprintf("%s/app.log", logDir), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		logrus.WithError(err).Fatal("Falló al abrir archivo de log")
	}
	// Importante: Cierra el archivo cuando la aplicación termine (usar defer en main si es necesario)
	// defer logFile.Close() // Añadir esto en main.go

	// Configurar multi-writer para escribir a consola y archivo
	mw := io.MultiWriter(os.Stdout, logFile)
	logrus.SetOutput(mw)

	// Configurar formato (opcional, el formato de texto es por defecto)
	logrus.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
	})

	// Establecer nivel de log
	logrus.SetLevel(logrus.InfoLevel) // O logrus.DebugLevel para más detalle, logrus.ErrorLevel para menos
	logrus.Info("Logging configurado.")
}
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Go
IGNORE_WHEN_COPYING_END

Necesitas importar "io" y "os". Llama a setupLogging() al principio de main.

Paso 11: Integración en main.go (La CLI y Ejecución)

package main

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sirupsen/logrus"

	"stellar-rewards-system/config"
	"stellar-rewards-system/env"
	"stellar-rewards-system/models"
	"stellar-rewards-system/rewards"
	"stellar-rewards-system/scheduler"
	"stellar-rewards-system/stellar" // Importar el paquete stellar para InitHorizonClient
)

// LogFile global para poder cerrarlo
var logFile *os.File

// setupLogging configura logrus para escribir en stdout y un archivo.
func setupLogging() {
	logrus.SetOutput(os.Stdout) // Salida por defecto a consola

	// Crear directorio de logs si no existe
	logDir := "./logs"
	if _, err := os.Stat(logDir); os.IsNotExist(err) {
		err := os.Mkdir(logDir, 0755)
		if err != nil {
			logrus.WithError(err).Fatal("Falló al crear directorio de logs")
		}
	}

	// Abrir/crear archivo de log. Usar O_APPEND para no sobreescribir.
	var err error
	logFile, err = os.OpenFile(fmt.Sprintf("%s/app.log", logDir), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		logrus.WithError(err).Fatal("Falló al abrir archivo de log")
	}
	// DEFER CIERRE EN MAIN

	// Configurar multi-writer para escribir a consola y archivo
	mw := io.MultiWriter(os.Stdout, logFile)
	logrus.SetOutput(mw)

	// Configurar formato (opcional, el formato de texto es por defecto)
	logrus.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
	})

	// Establecer nivel de log (configurable, quizás desde env/config)
	logrus.SetLevel(logrus.InfoLevel)
	logrus.Info("Logging configurado.")
}


func main() {
	setupLogging()
	defer func() {
		if logFile != nil {
			logFile.Close()
		}
	}()

	logrus.Info("Iniciando sistema de recompensas Stellar...")

	// Cargar variables de entorno
	env.LoadEnv()

	// Cargar configuración
	cfg, err := config.LoadConfig()
	if err != nil {
		logrus.WithError(err).Fatal("Error al cargar la configuración.")
	}

	// Inicializar cliente Horizon
	stellar.InitHorizonClient(cfg.HorizonURL, cfg.Network)
	horizonClientGetter := stellar.GetHorizonClientGetter() // Obtener la interfaz

	// Inicializar cache de pagos (en memoria por simplicidad)
	payoutsCache := models.NewPayoutsCache()

	// Inicializar servicios de cálculo y pago
	calculator := rewards.NewCalculator(cfg, horizonClientGetter, payoutsCache)
	payoutExecutor := rewards.NewPayoutExecutor(cfg, horizonClientGetter, payoutsCache)

	// Inicializar planificador
	sched := scheduler.NewScheduler()
	defer sched.Stop() // Asegurarse de que el planificador se detenga al salir

	// Planificar tareas para cada programa activo
	for _, program := range cfg.RewardPrograms {
		if program.IsActive {
			// Pasar las funciones de los servicios al planificador
			calcFunc := func() {
				calculator.CalculateRewards()
			}
			payoutFunc := func() {
				payoutExecutor.ExecutePayouts()
			}
			err := sched.ScheduleProgram(program, calcFunc, payoutFunc)
			if err != nil {
				logrus.WithField("program_id", program.ProgramID).WithError(err).Error("Falló al planificar el programa.")
				// Decide si detener la aplicación o solo saltar este programa
			}
		} else {
			logrus.WithField("program_id", program.ProgramID).Info("Programa inactivo, no se planifica.")
		}
	}

	// Mostrar tareas planificadas
	logrus.Info("Tareas planificadas:")
	for _, entry := range sched.GetEntries() {
		logrus.Infof("- ID: %d, Próxima Ejecución: %s, Schedule: %v", entry.ID, entry.Next, entry.Schedule)
	}
    if len(sched.GetEntries()) == 0 {
        logrus.Info("No hay tareas planificadas activas.")
    }


	logrus.Info("Sistema de recompensas iniciado. Presiona CTRL+C para detener.")

	// Mantener la aplicación corriendo hasta recibir una señal de interrupción
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan // Esperar señal

	logrus.Info("Señal de interrupción recibida. Deteniendo sistema...")
	// Las funciones defer (sched.Stop(), logFile.Close()) se ejecutarán automáticamente
	// Aquí podrías añadir lógica para guardar estado si fuera necesario
	time.Sleep(2 * time.Second) // Dar tiempo a que los logs se escriban

	logrus.Info("Sistema de recompensas detenido.")
}
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Go
IGNORE_WHEN_COPYING_END

Paso 12: Prueba y Ejecución

Configura Stellar Testnet/Public: Asegúrate de tener cuentas en la red que vas a usar (testnet o public).

La cuenta de distribución (distribution_account_public_key) debe existir y tener fondos suficientes del reward_asset (y XLM para las fees de transacción).

Los participantes elegibles (holders o LPs) deben tener un trustline hacia el reward_asset para poder recibirlo. Si no lo tienen, la transacción de pago fallará con op_no_trust. Tu sistema actual no maneja esto automáticamente, es una mejora potencial.

Si estás en testnet, puedes usar el faucet para financiar cuentas: https://laboratory.stellar.org/#account-creator?network=test

Actualiza .env: Pon la clave secreta de tu cuenta de distribución en el archivo .env usando el formato correcto: STELLAR_SECRET_KEY_<CLAVE_PUBLICA_SIN_GUIONES>=S....

Actualiza config.json: Asegúrate de que las claves públicas, códigos de asset, issuers, frecuencias, etc., sean correctos para la red y los assets que quieres usar. Si usas testnet, usa assets de testnet.

Compila el Proyecto:

go build .
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Bash
IGNORE_WHEN_COPYING_END

Ejecuta el Sistema:

./stellar-rewards-system # O el nombre de tu ejecutable
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Bash
IGNORE_WHEN_COPYING_END

Observa la salida de la consola y los archivos de log en el directorio logs/. Deberías ver logs indicando que el planificador inició, las tareas fueron planificadas y, según las frecuencias que configuraste, se dispararán las tareas de cálculo y pago.

Para Probar Manualmente (Opcional):

Si no quieres esperar al cron, puedes modificar main.go temporalmente para llamar directamente a las funciones del calculator y payoutExecutor después de inicializarlos.

// ... (imports y setupLogging) ...

func main() {
	setupLogging()
	defer func() { /* ... */ }()

	logrus.Info("Iniciando sistema de recompensas Stellar...")

	env.LoadEnv()
	cfg, err := config.LoadConfig()
	if err != nil { logrus.WithError(err).Fatal("Error al cargar la configuración.") }

	stellar.InitHorizonClient(cfg.HorizonURL, cfg.Network)
	horizonClientGetter := stellar.GetHorizonClientGetter()

	payoutsCache := models.NewPayoutsCache()

	calculator := rewards.NewCalculator(cfg, horizonClientGetter, payoutsCache)
	payoutExecutor := rewards.NewPayoutExecutor(cfg, horizonClientGetter, payoutsCache)

	// ==== TEMPORAL: Ejecución manual para testing ====
	logrus.Info("Ejecutando cálculo y pago manualmente para testing...")

	// Puedes elegir un programa específico para probar
	// if len(cfg.RewardPrograms) > 0 {
	// 	programToTest := cfg.RewardPrograms[0] // O elige por ID
	// 	// Solo para este programa
	// 	calculator.CalculateRewardsForProgram(programToTest) // Necesitas modificar Calculator para permitir esto
	// 	payoutExecutor.ExecutePayoutsForProgram(programToTest) // Necesitas modificar PayoutExecutor para permitir esto
	// } else {
        // Ejecutar para todos los programas (como lo haría el cron)
        calculator.CalculateRewards() // Esto calcula para TODOS los programas activos
        payoutExecutor.ExecutePayouts() // Esto intenta pagar para TODOS los programas con pagos en cache
	// }


	logrus.Info("Ejecución manual completa. Puedes detener la aplicación o esperar al cron.")
	// Si no quieres que el cron corra después, comenta la sección del scheduler más abajo.

	// ==== Fin TEMPORAL ====


	// // Inicializar planificador (descomentar para la ejecución automática)
	// sched := scheduler.NewScheduler()
	// defer sched.Stop()

	// // Planificar tareas para cada programa activo (descomentar para la ejecución automática)
	// for _, program := range cfg.RewardPrograms {
	// 	if program.IsActive {
	// 		calcFunc := func() { calculator.CalculateRewards() } // O una función que acepte program ID
	// 		payoutFunc := func() { payoutExecutor.ExecutePayouts() } // O una función que acepte program ID
	// 		err := sched.ScheduleProgram(program, calcFunc, payoutFunc)
	// 		if err != nil {
	// 			logrus.WithField("program_id", program.ProgramID).WithError(err).Error("Falló al planificar el programa.")
	// 		}
	// 	}
	// }

	// // Mostrar tareas planificadas (descomentar)
	// logrus.Info("Tareas planificadas:")
	// for _, entry := range sched.GetEntries() {
	// 	logrus.Infof("- ID: %d, Próxima Ejecución: %s, Schedule: %v", entry.ID, entry.Next, entry.Schedule)
	// }
	// if len(sched.GetEntries()) == 0 {
    //     logrus.Info("No hay tareas planificadas activas.")
    // }


	// // Mantener la aplicación corriendo (descomentar para la ejecución automática)
	// logrus.Info("Sistema de recompensas iniciado. Presiona CTRL+C para detener.")
	// sigChan := make(chan os.Signal, 1)
	// signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	// <-sigChan

	logrus.Info("Sistema de recompensas detenido.")
}
IGNORE_WHEN_COPYING_START
content_copy
download
Use code with caution.
Go
IGNORE_WHEN_COPYING_END

Recuerda: Después de las pruebas manuales, vuelve a comentar la sección manual y descomenta la sección del scheduler si quieres que el sistema funcione automáticamente.

Consideraciones Avanzadas y Mejoras Potenciales:

Estado Persistente: La cache de pagos (PayoutsCache) es en memoria. Si la aplicación se reinicia, pierdes los pagos calculados pendientes. Implementa una base de datos (PostgreSQL, SQLite, etc.) para almacenar:

Pagos calculados pendientes.

Historial de pagos ejecutados (quién recibió cuánto, en qué transacción, cuándo).

Posiblemente, un registro de los participantes elegibles (para evitar escanear Horizon extensivamente cada vez).

Descubrimiento de Participantes Escalable: La estrategia accounts?asset=... puede no ser suficiente para millones de holders. Considera:

Usar Stellar-Core o Horizon stream para seguir las transacciones y actualizar una base de datos local con los saldos de los holders relevantes.

Usar el get-history de Stellar-Core para obtener un snapshot inicial.

Manejo de Errores de Pago:

op_no_trust: La cuenta receptora no tiene trustline para el asset. Puedes añadir lógica para crear el trustline (requiere XLM en la cuenta receptora) o simplemente loggear y saltar ese pago.

tx_insufficient_balance: La cuenta de distribución no tiene suficiente reward_asset o XLM para las fees. El sistema debe detectar esto y alertar.

tx_bad_seq: El número de secuencia usado es incorrecto. Asegúrate de que el manejo de secuencia sea robusto, especialmente si múltiples procesos o transacciones se envían desde la misma cuenta.

Reintentos: Implementa lógica de reintento para errores transitorios de red o Horizon.

Precisión Numérica: Aunque decimal es mejor que float64, Stellar usa números enteros divididos por 10^7 internamente. Asegúrate de que las conversiones de/a string y los cálculos con decimal manejen correctamente la precisión requerida por Stellar (7 decimales).

Observabilidad: Mejora el logging con métricas (número de participantes encontrados, total distribuido, transacciones enviadas/fallidas). Podrías integrar con sistemas de monitoreo como Prometheus.

Seguridad del Secret Key Cache: Si bien cargar desde .env es seguro, el cache en memoria mantiene las claves descifradas. Asegúrate de que el servidor donde corra la aplicación sea seguro. Para alta seguridad, considera usar soluciones de gestión de secretos o Hardware Security Modules (HSM).

Interfaz CLI Más Completa: Usa una librería como cobra para crear subcomandos (ej. rewards calculate <program_id>, rewards payout <program_id>, rewards status, rewards config-check).

State Management Avanzado: Implementa un sistema para marcar pagos individuales como procesados o fallidos para evitar doble gasto y permitir reintentos selectivos.

Configuración Dinámica: Si necesitas actualizar la configuración sin reiniciar la aplicación, podrías implementar un watcher en el archivo de configuración.

Documentación Adicional: Además de los comentarios en el código, crea un archivo README.md explicando cómo configurar y ejecutar el sistema.

Esta guía proporciona una base sólida para construir tu sistema de recompensas en Stellar con Go. Hemos cubierto la estructura del proyecto, la carga segura de configuración y claves, la interacción con Horizon para obtener datos de la red y enviar transacciones, la lógica básica de cálculo y pago, y la automatización con un planificador.

Recuerda que este código es un punto de partida. Para un sistema de producción, deberás dedicar tiempo a implementar las consideraciones avanzadas mencionadas, especialmente la persistencia de datos y el manejo robusto de errores.

¡Mucho éxito con tu proyecto!