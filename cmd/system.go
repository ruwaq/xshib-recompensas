package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/sirupsen/logrus" // Added for logging
	"github.com/spf13/cobra"
)

// Color constants are now defined in cmd/common.go

// systemCmd represents the system command group
var systemCmd = &cobra.Command{
	Use:   "system",
	Short: "Comandos relacionados con el sistema",
	Long:  `Permite ver logs y reportes del sistema.`,
}

var viewLogsCmd = &cobra.Command{
	Use:   "logs",
	Short: "Muestra las últimas líneas del archivo de log",
	Run: func(cmd *cobra.Command, args []string) {
		logrus.Infof("Executing 'system logs' command")
		appCtx := getAppContext()
		fmt.Printf("\n%s╭─────────────────────────────────────────╮%s\n", colorBlue, colorReset) // User-facing
		fmt.Printf("%s│%s      %sLOGS DEL SISTEMA%s        %s│%s\n", colorBlue, colorReset, colorBold+colorWhite, colorReset, colorBlue, colorReset) // User-facing
		fmt.Printf("%s╰─────────────────────────────────────────╯%s\n", colorBlue, colorReset) // User-facing
		fmt.Printf("\n%s⟳ Cargando logs del sistema...%s\n", colorCyan, colorReset) // User-facing

		if appCtx.LogFile == nil {
			logrus.Error("Archivo de log no inicializado al intentar ver logs.")
			fmt.Printf("%s✖ Archivo de log no inicializado.%s\n", colorRed, colorReset) // User-facing
			return
		}

		logFilePath := appCtx.LogFile.Name()
		file, err := os.Open(logFilePath)
		if err != nil {
			logrus.Errorf("Error al abrir archivo de log (%s): %v", logFilePath, err)
			fmt.Printf("%s✖ Error al abrir archivo de log (%s): %v%s\n", colorRed, logFilePath, err, colorReset) // User-facing
			return
		}
		defer file.Close()

		scanner := bufio.NewScanner(file)
		var lines []string
		for scanner.Scan() {
			lines = append(lines, scanner.Text())
		}
		if err := scanner.Err(); err != nil {
			logrus.Errorf("Error al leer archivo de log (%s): %v", logFilePath, err)
			fmt.Printf("%s✖ Error al leer archivo de log: %v%s\n", colorRed, err, colorReset) // User-facing
			return
		}

		fmt.Printf("\nMostrando últimas líneas de: %s%s%s\n\n", colorCyan, logFilePath, colorReset) // User-facing
		start := 0
		if len(lines) > 50 {
			start = len(lines) - 50
		}
		for i := start; i < len(lines); i++ {
			line := lines[i]
			var level, message string
			var colorCode string

			level = "UNKN"; message = line // Defaults

			levelEndIndex := strings.Index(line, "[")
			timestampEndIndex := strings.Index(line, "]")

			if levelEndIndex > 0 && timestampEndIndex > levelEndIndex {
				level = strings.ToUpper(line[:levelEndIndex])
				messageAndFields := ""
				if timestampEndIndex+1 < len(line) {
					messageAndFields = strings.TrimSpace(line[timestampEndIndex+1:])
				}

				firstFieldIndex := -1
				words := strings.Fields(messageAndFields)
				currentPos := 0
				for i, word := range words {
					if strings.Contains(word, "=") && len(strings.SplitN(word, "=", 2)) == 2 {
						wordStartIndex := strings.Index(messageAndFields[currentPos:], word)
						if wordStartIndex != -1 { firstFieldIndex = currentPos + wordStartIndex; break }
					}
					currentPos += len(word)
					if i+1 < len(words) {
						nextWordStartIndex := strings.Index(messageAndFields[currentPos:], words[i+1])
						if nextWordStartIndex != -1 { currentPos += nextWordStartIndex } else { break }
					}
				}
				if firstFieldIndex != -1 { message = strings.TrimSpace(messageAndFields[:firstFieldIndex]) } else { message = messageAndFields }
			}

			switch level {
			case "INFO": colorCode = colorGreen
			case "WARN", "WARNING": colorCode = colorYellow
			case "ERRO", "ERROR", "FATA", "FATAL", "PANI", "PANIC": colorCode = colorRed
			case "DEBU", "DEBUG", "TRAC", "TRACE": colorCode = colorFaint
			default: colorCode = colorReset
			}
			fmt.Printf("%s%s%s\n", colorCode, message, colorReset)
		}
		if len(lines) == 0 {
			fmt.Printf("%sEl archivo de log está vacío.%s\n", colorYellow, colorReset)
		}
	},
}

var failedPayoutsCmd = &cobra.Command{
	Use:   "failed-payouts",
	Short: "Muestra un reporte de pagos que fallaron persistentemente",
	Run: func(cmd *cobra.Command, args []string) {
		logrus.Infof("Executing 'system failed-payouts' command")
		appCtx := getAppContext()
		fmt.Printf("\n%s╭─────────────────────────────────────────╮%s\n", colorBlue, colorReset) // User-facing
		fmt.Printf("%s│%s %sREPORTE DE PAGOS FALLIDOS (Última Ejec.)%s %s│%s\n", colorBlue, colorReset, colorBold+colorRed, colorReset, colorBlue, colorReset) // User-facing
		fmt.Printf("%s╰─────────────────────────────────────────╯%s\n", colorBlue, colorReset) // User-facing

		failedPayouts := appCtx.PayoutExecutor.GetFailedPayouts() // This method should exist in PayoutExecutor

		if len(failedPayouts) == 0 {
			logrus.Info("No se encontraron pagos fallidos persistentes en la última ejecución.")
			fmt.Printf("\n%s✓ No hubo pagos fallidos registrados en la última ejecución manual de pagos.%s\n", colorGreen, colorReset) // User-facing
		} else {
			logrus.Warnf("Se encontraron %d pagos fallidos persistentes.", len(failedPayouts))
			fmt.Printf("\n%s⚠ Se registraron %d pagos que fallaron persistentemente:%s\n", colorYellow, len(failedPayouts), colorReset) // User-facing
			fmt.Println("--------------------------------------------------")                                                       // User-facing
			fmt.Printf("%s   CUENTA DESTINO                     | MONTO%s\n", colorBold, colorReset)                                  // User-facing
			fmt.Println("--------------------------------------------------")                                                       // User-facing
			for i, payout := range failedPayouts {
				logrus.WithFields(logrus.Fields{
					"account": payout.Account,
					"amount":  payout.Amount,
				}).Warn("Pago fallido persistente")
				fmt.Printf(" %2d. %s | %s%s%s\n", i+1, payout.Account, colorRed, payout.Amount, colorReset) // User-facing
			}
			fmt.Println("--------------------------------------------------")                                                                          // User-facing
			fmt.Printf("%sNota: Estos pagos no se completaron después de múltiples intentos (ver lógica PayoutExecutor).%s\n", colorFaint, colorReset) // User-facing
		}
	},
}


func init() {
	rootCmd.AddCommand(systemCmd)
	systemCmd.AddCommand(viewLogsCmd)
	systemCmd.AddCommand(failedPayoutsCmd)
}
