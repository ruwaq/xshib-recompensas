Okay, aquí tienes una documentación completa y detallada sobre los paquetes `txnbuild` y `horizonclient` del SDK de Stellar en Go, orientada a un desarrollador.

---

# Documentación Detallada del SDK de Stellar en Go (`txnbuild` y `horizonclient`)

Esta documentación cubre los paquetes principales `txnbuild` y `horizonclient` del SDK oficial de Stellar para Go. Está diseñada para desarrolladores que necesitan comprender a fondo cómo construir, firmar y enviar transacciones a la red Stellar, así como interactuar con la API de Horizon para consultar datos.

Se basa en la información disponible en [pkg.go.dev/github.com/stellar/go](https://pkg.go.dev/github.com/stellar/go) y el código fuente en [github.com/stellar/go](https://github.com/stellar/go).

**Índice:**

1.  Introducción al SDK de Stellar en Go
2.  Instalación
3.  Conceptos Fundamentales de Stellar (Relevantes para el SDK)
    *   Cuentas y Pares de Claves (Keypairs)
    *   Secuencia de Cuenta (Sequence Number)
    *   Fee (Comisión)
    *   Memo
    *   Timebounds (Límites de Tiempo)
    *   XDR y Base64
4.  Construcción y Firma de Transacciones (`txnbuild`)
    *   El Tipo `Transaction`
    *   Creando una Nueva Transacción
    *   Operaciones (`Operation` Interface)
        *   Tipos de Operaciones Comunes
        *   Añadiendo Operaciones
        *   Operaciones que requieren un Source Account (Fuente de la operación)
    *   Añadiendo Memo
    *   Añadiendo Timebounds
    *   Configurando la Fee
    *   Transacciones Fee Bump (`FeeBumpTransaction`)
    *   Firmando la Transacción
    *   Construyendo, Firmando y Codificando (BuildSignEncode)
    *   Obteniendo el XDR y el Hash de la Transacción
5.  Interacción con Horizon (`horizonclient`)
    *   El Tipo `Client`
    *   Clientes Predeterminados y Personalizados
    *   Métodos de Consulta (Fetching Data)
        *   Cuentas (Accounts)
        *   Transacciones (Transactions)
        *   Operaciones (Operations)
        *   Ledgers
        *   Activos (Assets)
        *   Ofertas (Offers)
        *   Claimable Balances
        *   Liquidity Pools
        *   Efectos (Effects)
        *   Rutas de Pago (Paths)
        *   Estadísticas de Fee (Fee Stats)
        *   Libro de Órdenes (Orderbook)
        *   Trades
        *   Pagos (Payments)
    *   Envío de Transacciones (`SubmitTransaction`)
    *   Streaming de Eventos
        *   Tipos de Streams Disponibles
        *   Uso Básico del Streaming
    *   Manejo de Errores de Horizon (`horizonclient.Error`)
6.  Ejemplos Prácticos
    *   Obtener el Balance de una Cuenta
    *   Enviar un Pago Simple
    *   Crear una Cuenta Nueva
    *   Escuchar Pagos Entrantes (Streaming)
7.  Consideraciones Adicionales
    *   Secuencia de Transacciones Consecutivas
    *   Cálculo Apropiado de la Fee
    *   Networks (Public vs Testnet)
    *   Multisig
8.  Recursos Adicionales

---

## 1. Introducción al SDK de Stellar en Go

El SDK de Stellar en Go es una colección de paquetes que permiten a los desarrolladores interactuar con la red Stellar utilizando el lenguaje de programación Go. Proporciona herramientas para:

*   Generar pares de claves Stellar.
*   Construir transacciones complejas con diversas operaciones.
*   Firmar transacciones utilizando claves secretas.
*   Codificar y decodificar transacciones en formato XDR (External Data Representation).
*   Interactuar con la API de Horizon para enviar transacciones, consultar el estado de la red, cuentas, activos, operaciones, etc.
*   Escuchar eventos en tiempo real mediante streaming.

Los dos paquetes centrales para la mayoría de las interacciones son:

*   `txnbuild`: Encargado de la construcción y firma de transacciones Stellar.
*   `horizonclient`: Encargado de la comunicación con una instancia de Horizon para consultar datos y enviar transacciones.

## 2. Instalación

Para instalar el SDK de Stellar en Go, simplemente usa `go get`:

```bash
go get github.com/stellar/go
```

Luego, puedes importar los paquetes necesarios en tu código Go:

```go
import (
    "github.com/stellar/go/clients/horizonclient"
    "github.com/stellar/go/keypair"
    "github.com/stellar/go/network"
    "github.com/stellar/go/txnbuild"
)
```

## 3. Conceptos Fundamentales de Stellar (Relevantes para el SDK)

Comprender estos conceptos es crucial antes de usar el SDK:

*   **Cuentas y Pares de Claves (Keypairs):** Cada cuenta Stellar está definida por un par de claves criptográficas: una clave pública (Public Key), que es la dirección de la cuenta (formato `G...`), y una clave secreta (Secret Key), que es necesaria para firmar transacciones (`S...`). El paquete `keypair` del SDK permite generarlos y manejarlos.
*   **Secuencia de Cuenta (Sequence Number):** Cada cuenta tiene un número de secuencia. Cada transacción originada por una cuenta debe tener un número de secuencia *exactamente uno mayor* que el número de secuencia actual de la cuenta. Esto previene ataques de replay y asegura que las transacciones se procesen en el orden correcto. Horizon actualiza el número de secuencia de la cuenta después de que una transacción válida se aplica al ledger. El SDK te ayuda a obtener el número de secuencia actual desde Horizon.
*   **Fee (Comisión):** Cada transacción en Stellar requiere una fee. El SDK te permite especificar la fee deseada. La fee mínima actual es 100 stroops (0.00001 XLM) por operación incluida en la transacción. El fee base de la red puede variar dinámicamente. Es recomendable consultar las estadísticas de fee en Horizon.
*   **Memo:** Un memo es un campo opcional que se puede incluir en una transacción para añadir información adicional. Hay varios tipos de memo (Text, ID, Hash, Return). El SDK soporta todos ellos.
*   **Timebounds (Límites de Tiempo):** Los timebounds definen un rango de tiempo (ledger sequence o timestamp UNIX) durante el cual una transacción es válida. Si el ledger actual está fuera de este rango, la transacción será rechazada. Esto es útil para prevenir que transacciones antiguas sean ejecutadas inesperadamente.
*   **XDR y Base64:** Stellar utiliza XDR (External Data Representation) para serializar transacciones y otros datos de la red. La API de Horizon a menudo trabaja con la representación Base64 de los objetos XDR. El SDK maneja la codificación/decodificación XDR/Base64 internamente, pero necesitarás la representación Base64 del XDR de la transacción para enviarla a Horizon.

## 4. Construcción y Firma de Transacciones (`txnbuild`)

El paquete `txnbuild` es donde defines y preparas tus transacciones.

### El Tipo `Transaction`

La estructura principal es `txnbuild.Transaction`. Representa una transacción en la red Stellar. Sus campos clave son:

*   `SourceAccount`: La cuenta que inicia la transacción. Debe incluir su número de secuencia actual. Se representa típicamente con `txnbuild.SimpleAccount`.
*   `Operations`: Un slice (`[]txnbuild.Operation`) de las operaciones que componen la transacción.
*   `Memo`: El memo opcional de la transacción (puede ser `nil`).
*   `Timebounds`: Los límites de tiempo opcionales (puede ser `nil`).
*   `Fee`: La fee máxima que estás dispuesto a pagar por la transacción (en stroops).
*   `Network`: La red a la que pertenece la transacción (ej. `network.Public`, `network.TestNetwork`). Necesario para firmar correctamente.

### Creando una Nueva Transacción

Utilizas `txnbuild.NewTransaction` para crear una nueva instancia de `Transaction`. Necesitas:

1.  La cuenta de origen (`txnbuild.SimpleAccount`), obtenida usualmente consultando Horizon.
2.  El memo (`txnbuild.Memo`, puede ser `nil`).
3.  Los timebounds (`txnbuild.Timebounds`, puede ser `nil`).
4.  La fee (`uint64`).
5.  La red (`network.Passphrase`).

**Ejemplo Básico:**

```go
import (
	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/keypair"
	"github.com/stellar/go/network"
	"github.com/stellar/go/txnbuild"
    "log"
)

func buildBasicTransaction(sourceKP *keypair.Full, destination string, amount string) (*txnbuild.Transaction, error) {
    // 1. Obtener la cuenta de origen (principalmente el número de secuencia)
    client := horizonclient.DefaultTestNetClient // O DefaultPublicNetClient
    sourceAccount, err := client.AccountDetail(horizonclient.AccountRequest{AccountID: sourceKP.Address()})
    if err != nil {
        return nil, err
    }

    // 2. Definir la operación (un pago simple)
    paymentOp := txnbuild.Payment{
        Destination: destination,
        Asset:       txnbuild.NativeAsset{}, // XLM
        Amount:      amount, // Cantidad como string
    }

    // 3. Crear la transacción
    // La fee mínima es 100 stroops * número de operaciones
    // Puedes obtener una fee recomendada de Horizon si lo deseas
    fee := uint64(100 * len([]txnbuild.Operation{&paymentOp}))

    tx, err := txnbuild.NewTransaction(
        txnbuild.Account{
            AccountID: sourceAccount.AccountID,
            Sequence:  sourceAccount.Sequence,
        },
        txnbuild.WithOperations(&paymentOp), // Añadir la operación usando WithOperations
        txnbuild.WithMemo(nil), // O nil si no hay memo
        txnbuild.WithTimebounds(txnbuild.NewTimeout(300)), // 5 minutos de validez
        txnbuild.WithBaseFee(fee),
        txnbuild.WithNetwork(network.TestNetworkPassphrase), // O network.PublicNetworkPassphrase
    )
    if err != nil {
        return nil, err
    }

    return tx, nil
}
```

**Nota:** `txnbuild.NewTransaction` acepta `txnbuild.TransactionOption` variádicos para configurar la transacción (operaciones, memo, timebounds, fee, network). Esto es más moderno y preferible a configurar los campos directamente.

### Operaciones (`Operation` Interface)

Una transacción se compone de una o más operaciones. Cada operación realiza una acción específica en el ledger de Stellar. El paquete `txnbuild` proporciona structs para cada tipo de operación, todos los cuales implementan la interfaz `txnbuild.Operation`.

**Tipos de Operaciones Comunes:**

*   `Payment`: Envía un activo de una cuenta a otra.
*   `CreateAccount`: Crea una nueva cuenta en la red.
*   `ChangeTrust`: Establece o elimina una línea de confianza para un activo (permite a una cuenta poseer un activo que no sea XLM).
*   `ManageBuyOffer`, `ManageSellOffer`: Crea, actualiza o elimina una oferta en el libro de órdenes descentralizado de Stellar.
*   `PathPaymentStrictReceive`, `PathPaymentStrictSend`: Envía un activo a través de múltiples saltos (activos intermedios) para llegar a un destino con un activo específico.
*   `SetOptions`: Modifica opciones de la cuenta de origen (master key, signers, flags, inflation destination, home domain, etc.).
*   `AllowTrust`: Permite o revoca que un trustline específico (entre el source account de esta operación y otra cuenta) transfiera el activo.
*   `MergeAccount`: Envía todos los saldos de la cuenta de origen a una cuenta destino y elimina la cuenta de origen.
*   `Inflation`: Permite a una cuenta votar por (si está configurada) o ejecutar la operación de inflación (si la inflación está habilitada y la cuenta gana la lotería). *Nota: La inflación ha sido deshabilitada en la red pública.*
*   `BumpSequence`: Avanza el número de secuencia de la cuenta a un valor específico o mayor.
*   `Clawback`: Permite al emisor de un activo revocar (`claw back`) una cantidad de ese activo de una cuenta si la cuenta de origen de la operación de clawback y la cuenta que posee el activo tienen el flag `AUTH_CLAWBACK_ENABLED` activado.
*   `ClawbackClaimableBalance`: Permite al emisor de un activo revocar (`claw back`) un claimable balance que contiene ese activo.

...y otras operaciones más avanzadas como `BeginSponsoringFutureReserves`, `EndSponsoringFutureReserves`, `RevokeSponsorship`, etc.

**Añadiendo Operaciones:**

Puedes añadir operaciones al crear la transacción usando `txnbuild.WithOperations` o al modificar una transacción existente.

```go
// Usando WithOperations al crear
tx, err := txnbuild.NewTransaction(
    sourceAccount,
    txnbuild.WithOperations(
        &paymentOp1,
        &paymentOp2, // Puedes añadir múltiples operaciones
        &changeTrustOp,
    ),
    // ... otras opciones
)

// O añadiendo a una transacción existente (menos común/recomendado después de crearla)
// tx.Operations = append(tx.Operations, &newOperation)
```

**Operaciones que requieren un Source Account (Fuente de la operación):**

Cada operación puede tener su propio `SourceAccount` especificado. Si no se especifica, utiliza el `SourceAccount` de la transacción. Esto es útil en escenarios multisig o cuando una operación es realizada por una cuenta diferente a la que paga la fee.

```go
// Operación con un source account específico
paymentOpWithSource := txnbuild.Payment{
    SourceAccount: "GD...XYZ", // La cuenta que realmente envía el pago, no necesariamente la que paga la fee de la transacción
    Destination:   "GA...123",
    Asset:         txnbuild.NativeAsset{},
    Amount:        "10",
}
```

### Añadiendo Memo

Puedes añadir un memo usando `txnbuild.WithMemo`:

```go
// Memo de Texto
memoText := txnbuild.NewMemoText("Pago para factura #123")
tx, err := txnbuild.NewTransaction(..., txnbuild.WithMemo(memoText), ...)

// Memo de ID
memoID := txnbuild.NewMemoID(1234567890)
tx, err := txnbuild.NewTransaction(..., txnbuild.WithMemo(memoID), ...)

// Memo de Hash (necesita un slice de 32 bytes)
memoHash, err := txnbuild.NewMemoHashFromBase64("...") // O desde []byte directamente
tx, err := txnbuild.NewTransaction(..., txnbuild.WithMemo(memoHash), ...)

// Memo de Return (necesita un slice de 32 bytes)
memoReturn, err := txnbuild.NewMemoReturnFromBase64("...") // O desde []byte directamente
tx, err := txnbuild.NewTransaction(..., txnbuild.WithMemo(memoReturn), ...)

// Sin Memo (por defecto si no usas WithMemo, o puedes usar nil)
tx, err := txnbuild.NewTransaction(..., txnbuild.WithMemo(nil), ...)
```

### Añadiendo Timebounds

Define el rango de validez de la transacción.

```go
// Timebounds usando timestamps UNIX (segundos)
timebounds, err := txnbuild.NewTimebounds(uint64(startTimeUnix), uint64(endTimeUnix))
tx, err := txnbuild.NewTransaction(..., txnbuild.WithTimebounds(timebounds), ...)

// Timebounds usando números de ledger sequence
timeboundsLedger, err := txnbuild.NewLedgerTimebounds(uint32(startLedger), uint32(endLedger))
tx, err := txnbuild.NewTransaction(..., txnbuild.WithTimebounds(timeboundsLedger), ...)

// Timebounds usando un timeout (útil para transacciones de corta duración)
// Crea timebounds basados en el timestamp actual + un offset en segundos
timeoutBounds := txnbuild.NewTimeout(300) // Válida por 5 minutos
tx, err := txnbuild.NewTransaction(..., txnbuild.WithTimebounds(timeoutBounds), ...)

// Sin Timebounds (por defecto si no usas WithTimebounds, no recomendado para la mayoría de las transacciones)
tx, err := txnbuild.NewTransaction(..., txnbuild.WithTimebounds(nil), ...)
```

### Configurando la Fee

La fee se especifica al crear la transacción usando `txnbuild.WithBaseFee`. La fee total será `BaseFee * (1 + número de operaciones)`.

```go
// Calcular la fee mínima (100 stroops por operación)
baseFee := uint64(100)
numberOfOps := len(tx.Operations()) // Asumiendo que tx ya tiene operaciones añadidas
totalFee := baseFee * uint64(numberOfOps)

// O simplemente usar baseFee 100 y dejar que Horizon calcule la fee total
baseFee = uint64(100)
tx, err := txnbuild.NewTransaction(..., txnbuild.WithBaseFee(baseFee), ...)
```

Es muy recomendable obtener estadísticas de fee de Horizon (`GetFeeStats`) para determinar una fee competitiva, especialmente en momentos de alta carga de red.

### Transacciones Fee Bump (`FeeBumpTransaction`)

Una transacción Fee Bump envuelve una transacción "inner" (interior) y permite que una cuenta *diferente* a la fuente de la transacción inner pague la fee. Esto es útil si la cuenta fuente no tiene suficientes XLM para la fee, o para aumentar la prioridad de una transacción existente que no se está confirmando.

```go
import "github.com/stellar/go/xdr"

func createFeeBumpTransaction(innerTx *txnbuild.Transaction, feeSourceKP *keypair.Full, fee uint64) (*txnbuild.FeeBumpTransaction, error) {
    // 1. Convertir la transacción interna a su representación XDR
    innerTxXDR, err := innerTx.Base64()
    if err != nil {
        return nil, err
    }

    // 2. Crear la transacción Fee Bump
    feeBumpTx, err := txnbuild.NewFeeBumpTransaction(
        txnbuild.FeeBumpTransactionParams{
            InnerTx:       innerTxXDR, // XDR codificado en Base64 de la tx interna
            FeeAccount:    feeSourceKP.Address(), // La cuenta que pagará la fee
            BaseFee:       fee, // La fee que la cuenta pagadora está dispuesta a pagar
        },
    )
    if err != nil {
        return nil, err
    }

    // 3. Firmar la transacción Fee Bump
    // La Fee Bump transaction es firmada ÚNICAMENTE por la cuenta que paga la fee.
    err = feeBumpTx.Sign(network.TestNetworkPassphrase, feeSourceKP) // O network.PublicNetworkPassphrase
    if err != nil {
        return nil, err
    }

    return feeBumpTx, nil
}
```

**Importante:** La transacción Fee Bump *no* necesita ser firmada por la cuenta fuente de la transacción interna si ésta ya está firmada. La transacción interna debe estar firmada por sus firmantes requeridos. La Fee Bump solo necesita ser firmada por la cuenta que paga la fee.

### Firmando la Transacción

Una transacción debe ser firmada por la clave secreta de la cuenta fuente de la transacción (y posiblemente otros firmantes si la cuenta tiene configuración multisig) antes de poder ser enviada a Horizon.

```go
func signTransaction(tx *txnbuild.Transaction, sourceKP *keypair.Full) error {
    // El sourceKP es el keypair completo (publica y secreta) de la cuenta fuente de la transacción.
    // La firma requiere la clave secreta.
    err := tx.Sign(network.TestNetworkPassphrase, sourceKP) // Usa la red correcta
    if err != nil {
        return err
    }
    return nil
}
```

Si la cuenta fuente tiene firmantes adicionales configurados (multisig), la transacción debe ser firmada por suficientes firmantes para alcanzar el peso (`weight`) necesario para la operación o la transacción en general. Puedes añadir múltiples firmas llamando a `tx.Sign` varias veces con diferentes `keypair.Full`.

### Construyendo, Firmando y Codificando (BuildSignEncode)

El SDK proporciona un método de conveniencia que combina la construcción, firma y codificación a Base64: `BuildSignEncode`.

```go
func buildSignEncodeTransaction(sourceKP *keypair.Full, ops []txnbuild.Operation, memo txnbuild.Memo, timebounds txnbuild.Timebounds, baseFee uint64, networkPassphrase string) (string, error) {
    sourceAccount, err := horizonclient.DefaultTestNetClient.AccountDetail(horizonclient.AccountRequest{AccountID: sourceKP.Address()})
    if err != nil {
        return "", err
    }

    tx, err := txnbuild.NewTransaction(
        txnbuild.Account{
            AccountID: sourceAccount.AccountID,
            Sequence:  sourceAccount.Sequence,
        },
        txnbuild.WithOperations(ops...),
        txnbuild.WithMemo(memo),
        txnbuild.WithTimebounds(timebounds),
        txnbuild.WithBaseFee(baseFee),
        txnbuild.WithNetwork(networkPassphrase),
    )
    if err != nil {
        return "", err
    }

    // Este método combina tx.Sign() y tx.Base64()
    txeBase64, err := tx.BuildSignEncode(networkPassphrase, sourceKP)
    if err != nil {
        return "", err
    }

    return txeBase64, nil // Esto es el XDR codificado en Base64 listo para ser enviado a Horizon
}
```
Este método es útil para transacciones simples firmadas por una sola clave. Para multisig, deberás construir (`NewTransaction`), obtener la representación XDR, firmarla con múltiples claves (`Sign`), y finalmente obtener el Base64 (`Base64`).

### Obteniendo el XDR y el Hash de la Transacción

Una vez que la transacción está construida y firmada, puedes obtener su representación XDR en Base64, que es lo que necesitas para enviarla a Horizon. También puedes obtener su hash.

```go
func getTxXDRAndHash(signedTx *txnbuild.Transaction) (string, string, error) {
    // XDR (Base64-encoded)
    txeBase64, err := signedTx.Base64()
    if err != nil {
        return "", "", err
    }

    // Transaction Hash (identificador único de la transacción)
    txHash, err := signedTx.Hash()
     if err != nil {
        return "", "", err
    }

    // El hash se devuelve como un slice de bytes. Puedes necesitar formatearlo,
    // por ejemplo, a string hexadecimal.
    txHashHex := fmt.Sprintf("%x", txHash) // Necesitas importar "fmt"

    return txeBase64, txHashHex, nil
}
```

## 5. Interacción con Horizon (`horizonclient`)

El paquete `horizonclient` te permite comunicarte con una API de Horizon para consultar datos sobre el estado de la red y enviar transacciones.

### El Tipo `Client`

`horizonclient.Client` es la estructura principal. Contiene la URL del endpoint de Horizon y métodos para realizar varias solicitudes HTTP a esa instancia.

### Clientes Predeterminados y Personalizados

El SDK proporciona clientes preconfigurados para las redes pública y de prueba de Stellar:

*   `horizonclient.DefaultPublicNetClient`: Apunta al Horizon público oficial (`https://horizon.stellar.org`).
*   `horizonclient.DefaultTestNetClient`: Apunta al Horizon de la red de prueba oficial (`https://horizon-testnet.stellar.org`).

Puedes crear un cliente personalizado si estás ejecutando tu propia instancia de Horizon o usando un proveedor diferente:

```go
// Cliente personalizado
customClient := horizonclient.New("https://my-custom-horizon.com")
```

Puedes configurar opciones adicionales en un cliente personalizado, como timeouts, headers, etc.

```go
customClientWithOptions := horizonclient.Client{
    HorizonURL: "https://my-custom-horizon.com",
    HTTP: &http.Client{
        Timeout: 10 * time.Second,
    },
    // Puedes añadir más configuraciones aquí
}
```

### Métodos de Consulta (Fetching Data)

El cliente Horizon proporciona métodos para obtener datos de varios endpoints de la API de Horizon. Estos métodos típicamente toman una estructura de solicitud (ej. `AccountRequest`, `TransactionRequest`, `LedgersRequest`) como argumento, que permite especificar filtros, paginación (cursor, límite, orden) y otras opciones.

**Patrón General:**

```go
// Obtener un único recurso por ID
resource, err := client.GetResourceDetail(RequestStruct{ID: "..."})

// Obtener una lista de recursos
resourcesPage, err := client.GetAllResources(RequestStruct{
    ForAccount: "...",
    Cursor:     "...",
    Limit:      10,
    Order:      "desc",
})
// Para iterar sobre páginas: el struct de respuesta de lista usualmente tiene un método .Next()
// o puedes manejar la paginación manualmente con el cursor.

```

Aquí hay un resumen de los métodos comunes, agrupados por tipo de recurso:

*   **Cuentas (Accounts):**
    *   `AccountDetail(AccountRequest)`: Obtiene los detalles de una cuenta específica por su ID.
    *   `Accounts(AccountsRequest)`: Lista cuentas con filtros opcionales.

*   **Transacciones (Transactions):**
    *   `SubmitTransaction(transactionXDRBase64 string)`: Envía una transacción firmada a la red. Devuelve la respuesta de envío. **Este es el método clave para enviar tu transacción construida y firmada.**
    *   `TransactionDetail(TransactionRequest)`: Obtiene los detalles de una transacción específica por su ID (hash).
    *   `Transactions(TransactionsRequest)`: Lista transacciones con filtros (por cuenta, ledger, claimable balance, etc.) y paginación.

*   **Operaciones (Operations):**
    *   `OperationDetail(OperationRequest)`: Obtiene los detalles de una operación específica por su ID.
    *   `Operations(OperationsRequest)`: Lista operaciones con filtros (por cuenta, transacción, ledger) y paginación.

*   **Ledgers:**
    *   `LedgerDetail(LedgerRequest)`: Obtiene los detalles de un ledger específico por su ID o secuencia.
    *   `Ledgers(LedgersRequest)`: Lista ledgers con paginación.

*   **Activos (Assets):**
    *   `Assets(AssetsRequest)`: Lista activos con filtros opcionales y paginación.

*   **Ofertas (Offers):**
    *   `Offers(OffersRequest)`: Lista ofertas con filtros (por cuenta, por par de activos) y paginación.

*   **Claimable Balances:**
    *   `ClaimableBalanceDetail(ClaimableBalanceRequest)`: Obtiene detalles de un claimable balance por su ID.
    *   `ClaimableBalances(ClaimableBalancesRequest)`: Lista claimable balances con filtros y paginación.

*   **Liquidity Pools:**
    *   `LiquidityPoolDetail(LiquidityPoolRequest)`: Obtiene detalles de un liquidity pool por su ID.
    *   `LiquidityPools(LiquidityPoolsRequest)`: Lista liquidity pools con filtros y paginación.

*   **Efectos (Effects):**
    *   `Effects(EffectsRequest)`: Lista efectos (cambios en las cuentas, etc.) con filtros (por cuenta, operación, transacción, ledger) y paginación.

*   **Rutas de Pago (Paths):**
    *   `StrictReceivePaths(StrictReceivePathsRequest)`: Encuentra rutas de pago para una cantidad *exacta* de un activo destino.
    *   `StrictSendPaths(StrictSendPathsRequest)`: Encuentra rutas de pago para una cantidad *exacta* de un activo de envío.

*   **Estadísticas de Fee (Fee Stats):**
    *   `FeeStats()`: Obtiene estadísticas actuales sobre las fees de transacción en la red. Utiliza esto para determinar una fee razonable.

*   **Libro de Órdenes (Orderbook):**
    *   `OrderBook(OrderBookRequest)`: Obtiene el libro de órdenes para un par de activos.

*   **Trades:**
    *   `Trades(TradesRequest)`: Lista trades ejecutados con filtros (por par de activos, por cuenta, por ledger, por liquidity pool) y paginación.

*   **Pagos (Payments):**
    *   `Payments(PaymentsRequest)`: Un subconjunto de `Operations` que solo lista operaciones de pago (`Payment`, `PathPaymentStrictReceive`, `PathPaymentStrictSend`). Utiliza filtros (por cuenta, por transacción, por ledger) y paginación.

*   **Inflación:**
    *   `RunInflation()`: Ejecuta la operación de inflación. *Nota: Obsoleta en la red pública.*

### Envío de Transacciones (`SubmitTransaction`)

Este es uno de los métodos más importantes. Toma el XDR codificado en Base64 de una transacción firmada y lo envía a Horizon para su inclusión en el ledger.

```go
import (
    "fmt"
	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/keypair"
	"github.com/stellar/go/network"
	"github.com/stellar/go/txnbuild"
    "log"
)

func submitSignedTransaction(signedTxBase64XDR string) (*horizonclient.SubmitTransactionResponse, error) {
    client := horizonclient.DefaultTestNetClient // O DefaultPublicNetClient

    // SubmitTransaction toma el XDR (Base64-encoded) de la transacción.
    resp, err := client.SubmitTransaction(signedTxBase64XDR)
    if err != nil {
        // Manejar errores de Horizon (ver sección siguiente)
        horizonError, ok := err.(*horizonclient.Error)
        if ok {
            log.Printf("Error submitting transaction: %+v", horizonError.Problem)
            // Accede a detalles del error, como horizonError.Problem.Extras.ResultCodes
            return nil, fmt.Errorf("Horizon error: %s (Codes: %+v)", horizonError.Problem.Title, horizonError.Problem.Extras.ResultCodes)
        }
        return nil, fmt.Errorf("unknown error submitting transaction: %w", err)
    }

    log.Printf("Transaction submitted successfully! Hash: %s", resp.Hash)
    return resp, nil
}
```

La respuesta `horizonclient.SubmitTransactionResponse` contiene el hash de la transacción y otra información relevante si la presentación fue exitosa.

### Streaming de Eventos

Horizon permite suscribirse a streams de eventos en tiempo real (nuevas transacciones, operaciones, pagos, etc.) en lugar de consultarlos repetidamente (polling). El cliente Horizon del SDK de Go soporta esto a través de métodos `Stream...`.

**Patrón General:**

```go
// Crea el request
req := horizonclient.ResourceRequest{
    // Filtros, por ejemplo, ForAccount: "...", Cursor: "now",
    Cursor: "now", // Empieza a escuchar eventos desde ahora
}

// Llama al método Stream
stream := client.StreamResources(req, func(event interface{}) {
    // Esta función se llama para cada evento recibido
    fmt.Printf("Recibido evento: %+v\n", event)

    // Típicamente, haces un type assertion para saber qué tipo de evento es
    switch e := event.(type) {
    case txnbuild.Payment: // Ejemplo para un stream de pagos
        fmt.Printf("Payment from %s to %s of %s %s\n", e.SourceAccount, e.Destination, e.Amount, e.Asset.String())
    // ... otros tipos de eventos
    default:
         fmt.Printf("Received unknown event type: %T\n", event)
    }
})

// El stream.Init() es NO bloqueante. La función de callback se ejecuta en un goroutine separado.
// Necesitas alguna forma de mantener tu programa principal vivo para seguir recibiendo eventos,
// por ejemplo, usando un select {} o esperando a que un Context se cancele.

// Para detener el stream, puedes usar un context.Context
ctx, cancel := context.WithCancel(context.Background())
go func() {
    // Alguna lógica para decidir cuándo parar, ej. después de X eventos o Y segundos
    time.Sleep(60 * time.Second)
    cancel() // Cancela el context
}()

// Inicia el stream. Bloqueará hasta que el contexto se cancele o haya un error.
err := client.StreamResources(ctx, req, func(event interface{}) { ... })
if err != nil {
    log.Printf("Stream finished with error: %v", err)
} else {
    log.Println("Stream finished cleanly.")
}
```

**Tipos de Streams Disponibles:**

*   `StreamAccounts`: Para cambios en cuentas.
*   `StreamLedgers`: Para nuevos ledgers cerrados.
*   `StreamOperations`: Para nuevas operaciones.
*   `StreamTransactions`: Para nuevas transacciones.
*   `StreamEffects`: Para nuevos efectos.
*   `StreamTrades`: Para nuevos trades ejecutados.
*   `StreamPayments`: Para nuevos pagos.

El `Cursor` en la solicitud de streaming es crucial. `Cursor("now")` inicia el stream desde el ledger actual. Puedes usar el ID de un ledger, transacción, operación o efecto anterior para empezar el stream desde un punto específico del historial.

### Manejo de Errores de Horizon (`horizonclient.Error`)

Cuando una llamada a Horizon falla (ej. enviar una transacción inválida, consultar un recurso que no existe), el SDK devuelve un error que puede ser de tipo `*horizonclient.Error`. Esta estructura contiene detalles del problema devuelto por la API de Horizon, lo cual es fundamental para depurar.

```go
resp, err := client.SubmitTransaction(txeBase64)
if err != nil {
    horizonError, ok := err.(*horizonclient.Error)
    if ok {
        log.Printf("Horizon error submitting transaction:")
        log.Printf("  Status: %s", horizonError.Problem.Status)
        log.Printf("  Title: %s", horizonError.Problem.Title)
        log.Printf("  Detail: %s", horizonError.Problem.Detail)
        log.Printf("  Type: %s", horizonError.Problem.Type)
        if horizonError.Problem.Extras != nil {
             log.Printf("  Extras:")
             // Extras contiene detalles específicos del error, ej. result_codes
             log.Printf("    ResultCodes: %+v", horizonError.Problem.Extras.ResultCodes)
             log.Printf("    EnvelopeXDR: %s", horizonError.Problem.Extras.EnvelopeXDR) // XDR de la tx que falló
             log.Printf("    ResultXDR: %s", horizonError.Problem.Extras.ResultXDR) // XDR del resultado de la tx
        }
    } else {
        log.Printf("Non-Horizon error submitting transaction: %v", err)
    }
    return // O manejar el error de otra forma
}
```

Los `ResultCodes` dentro de `horizonError.Problem.Extras` son particularmente útiles. Muestran los códigos de resultado a nivel de transacción y a nivel de operación, indicando exactamente qué falló (ej. `tx_failed`, `op_underfunded`).

## 6. Ejemplos Prácticos

Estos ejemplos combinan `txnbuild` y `horizonclient`.

### Obtener el Balance de una Cuenta

```go
package main

import (
	"fmt"
	"log"

	"github.com/stellar/go/clients/horizonclient"
)

func main() {
    accountID := "G..." // Reemplaza con una Stellar Public Key válida

    client := horizonclient.DefaultTestNetClient // O DefaultPublicNetClient

    accountRequest := horizonclient.AccountRequest{AccountID: accountID}
    account, err := client.AccountDetail(accountRequest)
    if err != nil {
        log.Fatalf("Error obteniendo detalles de la cuenta: %v", err)
    }

    fmt.Printf("Detalles de la cuenta %s:\n", account.AccountID)
    fmt.Printf("  Sequence: %s\n", account.Sequence)
    fmt.Printf("  Balances:\n")
    for _, balance := range account.Balances {
        assetType := balance.Asset.Type
        assetCode := balance.Asset.Code
        assetIssuer := balance.Asset.Issuer

        fmt.Printf("    - %s ", balance.Balance)
        if assetType == "native" {
            fmt.Printf("XLM\n")
        } else {
            fmt.Printf("%s (Issuer: %s)\n", assetCode, assetIssuer)
        }
    }
}
```

### Enviar un Pago Simple

Este ejemplo muestra cómo construir, firmar y enviar una transacción de pago XLM.

```go
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/keypair"
	"github.com/stellar/go/network"
	"github.com/stellar/go/txnbuild"
)

func main() {
    // !!! NUNCA uses una clave secreta hardcodeada en producción !!!
    // Usa métodos seguros para almacenar y acceder a claves secretas.
    sourceSecret := "SD..." // Reemplaza con la clave secreta de la cuenta origen
    destinationAddress := "GA..." // Reemplaza con la Public Key de la cuenta destino
    amount := "1.5" // Cantidad de XLM como string

    // 1. Cargar el keypair de la cuenta origen
    sourceKP, err := keypair.ParseFull(sourceSecret)
    if err != nil {
        log.Fatal(err)
    }
    sourceAccountID := sourceKP.Address()

    // 2. Obtener los detalles de la cuenta origen desde Horizon (principalmente el sequence number)
    client := horizonclient.DefaultTestNetClient // O DefaultPublicNetClient
    sourceAccount, err := client.AccountDetail(horizonclient.AccountRequest{AccountID: sourceAccountID})
    if err != nil {
        log.Fatal(err)
    }

    // 3. Crear la operación de pago
    paymentOp := txnbuild.Payment{
        Destination: destinationAddress,
        Asset:       txnbuild.NativeAsset{}, // XLM
        Amount:      amount,
    }

    // 4. Definir la red
    networkPassphrase := network.TestNetworkPassphrase // O network.PublicNetworkPassphrase

    // 5. Crear la transacción
    // Recomiendo obtener una fee razonable usando client.FeeStats()
    baseFee := uint64(100) // Fee base mínima por operación
    fee := baseFee * uint64(len([]txnbuild.Operation{&paymentOp}))

    tx, err := txnbuild.NewTransaction(
        txnbuild.Account{
            AccountID: sourceAccount.AccountID,
            Sequence:  sourceAccount.Sequence,
        },
        txnbuild.WithOperations(&paymentOp),
        txnbuild.WithBaseFee(fee),
        txnbuild.WithTimebounds(txnbuild.NewTimeout(300)), // Válido por 5 minutos
        txnbuild.WithNetwork(networkPassphrase),
    )
    if err != nil {
        log.Fatal(err)
    }

    // 6. Firmar la transacción
    err = tx.Sign(networkPassphrase, sourceKP)
    if err != nil {
        log.Fatal(err)
    }

    // 7. Obtener el XDR codificado en Base64
    txeBase64, err := tx.Base64()
    if err != nil {
        log.Fatal(err)
    }

    // 8. Enviar la transacción a Horizon
    resp, err := client.SubmitTransaction(txeBase64)
    if err != nil {
        // Manejar errores de Horizon
        horizonError, ok := err.(*horizonclient.Error)
        if ok {
             log.Fatalf("Error submitting transaction: %+v", horizonError.Problem)
        }
        log.Fatalf("Unknown error submitting transaction: %v", err)
    }

    fmt.Printf("Transacción enviada con éxito! Hash: %s\n", resp.Hash)
}
```

### Crear una Cuenta Nueva

Para crear una cuenta nueva, necesitas una cuenta *existente* (llamada funder o financiador) para pagar la fee y la reserva mínima (actualmente 0.5 XLM) de la nueva cuenta.

```go
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/keypair"
	"github.com/stellar/go/network"
	"github.com/stellar/go/txnbuild"
)

func main() {
    // !!! NUNCA uses una clave secreta hardcodeada en producción !!!
    // Usa métodos seguros.
    funderSecret := "SD..." // Reemplaza con la clave secreta de la cuenta financiadora

    // 1. Generar un NUEVO par de claves para la cuenta a crear
    newKP, err := keypair.Random()
    if err != nil {
        log.Fatal(err)
    }
    newAccountID := newKP.Address()
    newAccountSecret := newKP.Seed() // Guarda esta clave secreta de forma segura

    fmt.Printf("Creando nueva cuenta con:\n")
    fmt.Printf("  Public Key (Address): %s\n", newAccountID)
    fmt.Printf("  Secret Key (Seed): %s\n", newAccountSecret) // ¡Guárdala bien!

    // 2. Cargar el keypair de la cuenta financiadora
    funderKP, err := keypair.ParseFull(funderSecret)
    if err != nil {
        log.Fatal(err)
    }
    funderAccountID := funderKP.Address()

    // 3. Obtener detalles de la cuenta financiadora desde Horizon
    client := horizonclient.DefaultTestNetClient // O DefaultPublicNetClient
    funderAccount, err := client.AccountDetail(horizonclient.AccountRequest{AccountID: funderAccountID})
    if err != nil {
        log.Fatal(err)
    }

    // 4. Crear la operación CreateAccount
    startingBalance := "1.0" // Cantidad inicial (debe ser al menos la reserva mínima)
    createAccountOp := txnbuild.CreateAccount{
        Destination:   newAccountID,
        StartingBalance: startingBalance,
    }

    // 5. Definir la red
    networkPassphrase := network.TestNetworkPassphrase // O network.PublicNetworkPassphrase

    // 6. Crear la transacción (usando la cuenta financiadora como origen)
    baseFee := uint64(100)
    fee := baseFee * uint64(len([]txnbuild.Operation{&createAccountOp}))

    tx, err := txnbuild.NewTransaction(
        txnbuild.Account{
            AccountID: funderAccount.AccountID,
            Sequence:  funderAccount.Sequence,
        },
        txnbuild.WithOperations(&createAccountOp),
        txnbuild.WithBaseFee(fee),
        txnbuild.WithTimebounds(txnbuild.NewTimeout(300)), // Válido por 5 minutos
        txnbuild.WithNetwork(networkPassphrase),
    )
    if err != nil {
        log.Fatal(err)
    }

    // 7. Firmar la transacción (con la clave de la cuenta financiadora)
    err = tx.Sign(networkPassphrase, funderKP)
    if err != nil {
        log.Fatal(err)
    }

    // 8. Obtener el XDR codificado en Base64
    txeBase64, err := tx.Base64()
    if err != nil {
        log.Fatal(err)
    }

    // 9. Enviar la transacción a Horizon
    resp, err := client.SubmitTransaction(txeBase64)
    if err != nil {
        horizonError, ok := err.(*horizonclient.Error)
        if ok {
             log.Fatalf("Error submitting transaction: %+v", horizonError.Problem)
        }
        log.Fatalf("Unknown error submitting transaction: %v", err)
    }

    fmt.Printf("Transacción de creación de cuenta enviada con éxito! Hash: %s\n", resp.Hash)
    fmt.Printf("¡La nueva cuenta %s ahora está activa!\n", newAccountID)
}
```

### Escuchar Pagos Entrantes (Streaming)

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/txnbuild"
)

func main() {
    listenAccountID := "GA..." // Reemplaza con la Public Key de la cuenta a escuchar

    client := horizonclient.DefaultTestNetClient // O DefaultPublicNetClient

    // Prepara el request para el stream de pagos
    // Cursor("now") significa empezar a escuchar desde el ledger actual.
    // Si quieres historial, usa un cursor específico (ej. el ID de una operación anterior).
    req := horizonclient.PaymentRequest{
        ForAccount: listenAccountID,
        Cursor:     "now",
    }

    fmt.Printf("Escuchando pagos entrantes para la cuenta %s...\n", listenAccountID)

    // Usa un contexto para controlar la terminación del stream
    ctx, cancel := context.WithCancel(context.Background())

    // Configura un manejador de señales para detener el programa limpiamente (ej. Ctrl+C)
    sigCh := make(chan os.Signal, 1)
    signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
    go func() {
        <-sigCh // Espera una señal de interrupción
        fmt.Println("\nSeñal recibida, deteniendo stream...")
        cancel() // Cancela el contexto para detener el stream
    }()


    // Inicia el stream de pagos. La función de callback se ejecutará para cada pago.
    // Este método es bloqueante y se ejecuta hasta que el contexto se cancela o hay un error.
    err := client.StreamPayments(ctx, req, func(payment txnbuild.Payment) {
        // Filtra pagos salientes si solo quieres entrantes
        if payment.SourceAccount == listenAccountID {
            // Este pago es de la cuenta que estamos escuchando (saliente)
            return
        }
        // Este pago es para la cuenta que estamos escuchando (entrante)

        fmt.Printf("Pago entrante recibido:\n")
        fmt.Printf("  From: %s\n", payment.SourceAccount)
        fmt.Printf("  To: %s\n", payment.Destination) // Debería ser listenAccountID
        fmt.Printf("  Amount: %s\n", payment.Amount)
        fmt.Printf("  Asset: %s\n", payment.Asset.String())
        fmt.Printf("  Transaction Hash: %s\n", payment.TransactionHash)
        fmt.Printf("  Operation ID: %s\n", payment.ID)
        fmt.Println("---")
    })

    // Comprueba si el stream terminó por error
    if err != nil {
        // context.Canceled es un error esperado cuando cancelamos manualmente
        if err != context.Canceled {
             log.Fatalf("Stream terminated with error: %v", err)
        } else {
             log.Println("Stream terminated cleanly by context cancellation.")
        }
    } else {
        log.Println("Stream terminated cleanly.")
    }
}
```

## 7. Consideraciones Adicionales

*   **Secuencia de Transacciones Consecutivas:** Si envías varias transacciones desde la misma cuenta en rápida sucesión, *debes* obtener el número de secuencia de la cuenta *antes de construir cada transacción*. El número de secuencia de la cuenta en Horizon no se actualizará hasta que la transacción *anterior* se incluya en el ledger. Si intentas usar el mismo número de secuencia para dos transacciones, la segunda será rechazada. Usa `client.AccountDetail` para obtener el número de secuencia más reciente.
*   **Cálculo Apropiado de la Fee:** Si bien 100 stroops por operación es el mínimo, es posible que necesites pagar más para que tu transacción sea priorizada en la red, especialmente durante picos de actividad. Usa `client.FeeStats()` para obtener recomendaciones sobre la fee base.
*   **Networks (Public vs Testnet):** Asegúrate de usar el `horizonclient` correcto (`DefaultPublicNetClient` vs `DefaultTestNetClient`) y la `network.Passphrase` correcta (`network.PublicNetworkPassphrase` vs `network.TestNetworkPassphrase`) al construir y firmar transacciones. Usar la red incorrecta resultará en una firma inválida.
*   **Multisig:** Si la cuenta fuente tiene firmantes múltiples configurados, deberás usar `tx.Sign` varias veces con las claves secretas de los firmantes necesarios para alcanzar el umbral de firma. La transacción solo será válida si tiene suficientes firmas.

## 8. Recursos Adicionales

*   **Documentación de pkg.go.dev:**
    *   [`github.com/stellar/go/txnbuild`](https://pkg.go.dev/github.com/stellar/go/txnbuild)
    *   [`github.com/stellar/go/clients/horizonclient`](https://pkg.go.dev/github.com/stellar/go/clients/horizonclient)
    *   [`github.com/stellar/go/keypair`](https://pkg.go.dev/github.com/stellar/go/keypair)
    *   [`github.com/stellar/go/network`](https://pkg.go.dev/github.com/stellar/go/network)
*   **Código Fuente en GitHub:**
    *   [github.com/stellar/go](https://github.com/stellar/go)
*   **Documentación Oficial de Stellar para Desarrolladores:**
    *   [developers.stellar.org](https://developers.stellar.org/)
*   **Documentación de la API de Horizon:**
    *   [developers.stellar.org/api/introduction/](https://developers.stellar.org/api/introduction/)

---

Esta documentación te proporciona una base sólida para trabajar con los paquetes `txnbuild` y `horizonclient` del SDK de Stellar en Go. Para "cada detalle", siempre puedes consultar el código fuente del SDK y la documentación oficial de Stellar.