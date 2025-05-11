package cmd

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

// runCmd represents the command to run the application as a background service
var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Inicia el planificador del sistema de recompensas y lo mantiene en ejecución",
	Long: `Este comando inicia el planificador de tareas para cálculos y pagos automáticos
y mantiene la aplicación corriendo en primer plano. Usa Ctrl+C para detenerlo.
Los logs se seguirán mostrando en la consola y guardando en el archivo de log.`,
	RunE: persistentRunE, // Use the shared persistent run function
}

// persistentRunE is the actual logic for keeping the application alive.
// It can be called by rootCmd (as default action) or by runCmd.
func persistentRunE(cmd *cobra.Command, args []string) error {
	// Initialization (config, scheduler start, etc.) happens in main.go *before* Execute() is called.
	// This function's primary job is to keep the main goroutine alive after initialization.
	// getAppContext() // Call to ensure context is initialized, though it's already set in rootCmd.Execute
	
	// Log that the system is in persistent run mode.
	// The specific command name can be obtained from cmd.Use
	logrus.Infof("Sistema iniciado en modo '%s'. El sistema está operativo. Presiona Ctrl+C para salir.", cmd.Use) // Changed message
	if cmd.Use == "rewards-cli" { // If it's the root command
		fmt.Printf("\n%s[%s Sistema en ejecución (modo por defecto). Presiona Ctrl+C para detener. %s]%s\n", colorBold, colorGreen, colorReset, colorBold)
	} else { // If it's the 'run' command
		fmt.Printf("\n%s[%s Sistema en ejecución (comando 'run'). Presiona Ctrl+C para detener. %s]%s\n", colorBold, colorGreen, colorReset, colorBold)
	}

	// Block indefinitely. The signal handler set up in main.go will catch SIGINT/SIGTERM
	// and perform cleanup before exiting.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit // Wait for a termination signal

	// Signal received, the main signal handler should already be cleaning up.
	logrus.Infof("Señal de detención recibida en el comando '%s', permitiendo que el manejador principal termine.", cmd.Use)
	return nil // Return nil to indicate successful execution of this command's lifecycle
}

func init() {
	rootCmd.AddCommand(runCmd)
}
