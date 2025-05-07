// env.go - Carga segura de variables de entorno para claves secretas Stellar
// Comentarios en español para claridad según las reglas
package env

import (
	"os"
	"strings"

	"github.com/sirupsen/logrus"
)

// GetStellarSecretKey obtiene la clave secreta asociada a una clave pública Stellar
// Busca la variable de entorno con el formato STELLAR_SECRET_KEY_<PUBLIC_KEY>
func GetStellarSecretKey(publicKey string) string {
	envVar := "STELLAR_SECRET_KEY_" + strings.ToUpper(publicKey)
	secret := os.Getenv(envVar)
	// Si no se encuentra en el formato específico, intentar con la variable general
	if secret == "" {
		secret = os.Getenv("DISTRIBUTION_ACCOUNT_PRIVATE_KEY")
	}
	if secret == "" {
		logrus.Warnf("No se encontró la clave secreta para la cuenta de distribución %s. Asegúrate de definir %s en tu entorno.", publicKey, envVar)
	}
	return secret
}

// LoadEnv carga el archivo .env si existe
func LoadEnv() {
	// Esta función será llamada desde main.go
	// La carga real se realiza con godotenv.Load() en main.go
	// Puedes agregar lógica adicional aquí si es necesario
}
