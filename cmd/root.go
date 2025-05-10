package cmd

import (
	"fmt"
	"os"

	"github.com/munay/xshib-rewards-system/appcontext" // Need AppContext
	"github.com/spf13/cobra"
	// Other necessary imports will be added as commands are defined
)

var (
	// rootCmd represents the base command when called without any subcommands
	rootCmd = &cobra.Command{
		Use:   "rewards-cli", // Changed Use to be more CLI-like
		Short: "Sistema de Recompensas Stellar - Interfaz de Comandos",
		Long: `Interfaz de línea de comandos (CLI) para monitorear y controlar
el sistema de recompensas Stellar.

Si no se especifica ningún subcomando, el sistema se iniciará en modo de ejecución continua
(equivalente a 'rewards-cli run').

Use los subcomandos para interactuar con el sistema.`,
		Version: "0.1.0", // Added version
		// SilenceUsage is recommended for CLIs when errors occur
		SilenceUsage: true,
		RunE:         persistentRunE, // Default to persistent run mode
	}
	// appCtx will hold the application context, needs to be initialized in main.go
	// This is a simple way; dependency injection might be better for larger apps.
	appCtx *appcontext.AppContext
)

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute(ctx *appcontext.AppContext) {
	appCtx = ctx // Make context available to commands
	err := rootCmd.Execute()
	if err != nil {
		// Cobra already prints the error, just exit
		os.Exit(1)
	}
}

func init() {
	// Here you will define your flags and configuration settings if needed.
	// Example: rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is config.json)")
}

// Helper function (optional) to get the AppContext within commands
// Ensures commands don't run if context isn't properly passed.
func getAppContext() *appcontext.AppContext {
	if appCtx == nil {
		// This should not happen if Execute is called correctly from main
		fmt.Fprintln(os.Stderr, "Error fatal: AppContext no inicializado para comandos.")
		os.Exit(1)
	}
	return appCtx
}
