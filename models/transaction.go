// transaction.go - Modelos para información de transacciones
package models

import (
	"time"
)

// TransactionInfo representa información simplificada de una transacción
// para mostrar en la interfaz CLI
type TransactionInfo struct {
	Hash            string    // Hash de la transacción
	LedgerCloseTime time.Time // Tiempo de cierre del ledger
	Memo            string    // Memo de la transacción
	Successful      bool      // Si la transacción fue exitosa
	Amount          string    // Monto de la transacción (opcional)
	AssetCode       string    // Código del asset (opcional)
}
