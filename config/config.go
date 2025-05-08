// config.go - Carga y parseo de la configuración del sistema de recompensas Stellar
// Comentarios en español para claridad según las reglas
package config

import (
	"encoding/json"
	"io/ioutil"
	"os"
	// "strings" // No longer needed

	"github.com/munay/xshib-rewards-system/models"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

// Config representa la configuración global del sistema
// Estructura basada en config.json
// Puedes agregar campos adicionales si tu JSON lo requiere
type Config struct {
	Network        string                 `json:"network"`
	HorizonURL     string                 `json:"horizon_url"`
	RewardPrograms []models.RewardProgram `json:"reward_programs"`
}

// LoadConfig carga la configuración desde config.json usando Viper
func LoadConfig() (*Config, error) {
	viper.SetConfigName("config")
	viper.SetConfigType("json")
	viper.AddConfigPath(".")

	if err := viper.ReadInConfig(); err != nil {
		logrus.WithError(err).Error("No se pudo leer config.json")
		return nil, err
	}

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		logrus.WithError(err).Error("No se pudo deserializar la configuración")
		return nil, err
	}
	return &cfg, nil
}

// LoadConfigRaw permite cargar la configuración directamente desde el archivo (útil para pruebas)
func LoadConfigRaw(path string) (*Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	bytes, err := ioutil.ReadAll(file)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(bytes, &cfg); err != nil {
		return nil, err
	}

	// Secret keys are now loaded directly from JSON via the struct tag in models.RewardProgram

	// Add a check to warn if keys are missing in the loaded config
	for _, program := range cfg.RewardPrograms {
		if program.DistributionAccountSecretKey == "" {
			logrus.Warnf("Secret key for program %s (%s) is MISSING in config.json. Payouts for this program will fail.", program.ProjectName, program.ProgramID)
		}
	}


	return &cfg, nil
}
