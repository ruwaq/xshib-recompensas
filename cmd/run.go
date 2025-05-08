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
	Run: func(cmd *cobra.Command, args []string) {
		// Note: Initialization (config, scheduler start, etc.) happens in main.go *before* Execute() is called.
		// This command's primary job is to keep the main goroutine alive after initialization.
		_ = getAppContext() // Call to ensure context is initialized, but ignore the return value.

		logrus.Infof("Sistema iniciado en modo 'run'. El planificador está activo. Presiona Ctrl+C para salir.")
		fmt.Printf("\n%s[%s Sistema en ejecución. Presiona Ctrl+C para detener. %s]%s\n", colorBold, colorGreen, colorReset, colorBold)

		// Block indefinitely. The signal handler set up in main.go will catch SIGINT/SIGTERM
		// and perform cleanup before exiting.
		// We create a separate channel here just for blocking this specific command's Run function.
		quit := make(chan os.Signal, 1)
		signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
		<-quit // Wait for a termination signal

		// Signal received, the main signal handler should already be cleaning up.
		logrus.Info("Señal de detención recibida en el comando 'run', permitiendo que el manejador principal termine.")
		// No need to call os.Exit(0) here, let the main handler do it.
	},
}

func init() {
	rootCmd.AddCommand(runCmd)
}
