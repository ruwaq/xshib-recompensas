# Guía del Sistema de Recompensas Stellar

## Introducción

Este sistema automatiza la distribución de recompensas en la red Stellar, dirigido a usuarios que cumplen ciertos criterios definidos en programas de recompensas configurables. Actualmente, soporta dos tipos de programas:

1.  **Recompensas por Tenencia (Holding):** Premia a los usuarios por mantener un saldo mínimo de un activo específico durante un período determinado.
2.  **Recompensas por Pool de Liquidez (LP):** Premia a los usuarios que proveen liquidez a un pool específico en la red Stellar.

El sistema es configurable, utiliza tareas programadas para la ejecución periódica y ofrece una interfaz de línea de comandos (CLI) para monitoreo y operaciones manuales.

## Componentes Principales y Flujo de Trabajo

El sistema se organiza en varios paquetes y archivos clave:

### 1. Inicialización (`main.go`)

*   **Punto de Entrada:** Es el corazón de la aplicación.
*   **Configuración Inicial:**
    *   Configura el sistema de logging (`logrus`) para enviar mensajes tanto a la consola como a un archivo rotativo en `./logs/`.
    *   Carga variables de entorno (si existe `.env`).
    *   Carga la configuración principal desde `config.json`.
*   **Instanciación de Componentes:** Crea instancias de todos los módulos necesarios:
    *   Cliente Horizon (`stellar/client.go`).
    *   Caché de Pagos (`models.PayoutsCache`).
    *   Calculadora de Recompensas (`rewards/calculator.go`).
    *   Ejecutor de Pagos (`rewards/payout_executor.go`).
    *   Planificador de Tareas (`scheduler/scheduler.go`).
*   **Contexto de Aplicación (`appcontext/context.go`):** Crea un `AppContext` que contiene referencias compartidas a la configuración, clientes, caché, planificador, etc., para facilitar el acceso desde diferentes partes del sistema.
*   **Inicio del Planificador:** Inicia el planificador de tareas.
*   **Programación de Tareas:** Llama a `scheduleTasks` para configurar las tareas recurrentes (cálculo, pago, sondeo de config).
*   **Inicio de CLI:** Ejecuta `runCLI` para presentar el menú interactivo al usuario.

### 2. Configuración (`config.json`, `config/config.go`, `models/models.go`)

*   **`config.json`:** Archivo central en formato JSON que define el comportamiento del sistema. (Ver sección detallada más abajo).
*   **`config/config.go` y `models/models.go`:** Definen las estructuras Go (`structs`) que corresponden a la estructura del `config.json`, permitiendo cargar y manipular la configuración de forma tipada.

### 3. Planificación de Tareas (`scheduler/scheduler.go`, `main.go#scheduleTasks`)

*   **Motor:** Utiliza una librería como `gocron` para ejecutar funciones en intervalos definidos.
*   **Tareas Programadas:** La función `scheduleTasks` en `main.go` configura las siguientes tareas recurrentes:
    *   **Cálculo de Recompensas:** Para cada programa activo, se agenda una tarea que llama a `appCtx.Calculator.CalculateRewards` según su `calculation_frequency`.
    *   **Ejecución de Pagos:** Para cada programa activo, se agenda una tarea que llama a `appCtx.PayoutExecutor.ExecutePayouts` según su `payout_frequency`.
    *   **Vigilancia de Configuración:** Un proceso en segundo plano monitorea `config.json` en tiempo real para detectar cambios (ver sección 8).

### 4. Cálculo de Recompensas (`rewards/calculator.go`)

*   **Lógica Central:** Contiene la función `CalculateRewards`.
*   **Pasos:**
    1.  Identifica el tipo de programa (holding/LP).
    2.  Interactúa con el cliente Horizon (`stellar/client.go`) para obtener datos relevantes:
        *   **Holding:** Balances de cuentas que poseen el `target_asset`.
        *   **LP:** Participantes (holders de shares) del pool de liquidez especificado (`pool_id` o construido desde `pool_assets`).
    3.  Filtra los participantes según los criterios del programa (saldo mínimo, ¿duración?).
    4.  Calcula la porción de recompensa para cada participante elegible, usualmente proporcional a su balance/shares respecto al total elegible. El monto total a distribuir es `total_reward_amount_per_payout`.
    5.  Genera una lista de `CalculatedPayout` (struct con `Account` y `Amount`).
    6.  Almacena esta lista en el `PayoutsCache` (`models.PayoutsCache`) asociada al `program_id`.

### 5. Ejecución de Pagos (`rewards/payout_executor.go`)

*   **Lógica de Transacciones:** Contiene la función `ExecutePayouts`.
*   **Pasos:**
    1.  Obtiene los `CalculatedPayout` pendientes para el `program_id` desde `PayoutsCache`.
    2.  Si no hay pagos pendientes, termina.
    3.  Itera sobre los pagos pendientes.
    4.  Para cada pago:
        *   Construye una operación de pago Stellar (`txnbuild.Payment`) con el destinatario, el `reward_asset` y el monto.
        *   Llama a `stellar.SendTransaction` para crear, firmar (con `distribution_account_secret_key`) y enviar la transacción a la red Stellar.
        *   Registra el hash de la transacción si la sumisión fue exitosa.
        *   Acumula el monto pagado y registra la wallet pagada para el resumen.
        *   Marca el pago como `Paid` en el `PayoutsCache`.
    5.  Proporciona funciones para obtener el resumen (`GetPayoutSummary`) y el balance de la cuenta de distribución (`FetchDistributionAccountBalance`).

### 6. Interacción con Stellar (`stellar/client.go`)

*   **Wrapper de Horizon:** Abstrae las llamadas a la API de Horizon.
*   **Funcionalidades:**
    *   Inicialización del cliente Horizon.
    *   Obtención de detalles de cuentas y balances.
    *   Obtención de detalles de pools de liquidez y sus participantes.
    *   Obtención de transacciones recientes de la red.
    *   Construcción, firma y envío de transacciones (`SendTransaction`).
    *   Almacenamiento y recuperación del último hash de transacción enviado.

### 7. Interfaz de Línea de Comandos (CLI) (`main.go#runCLI`, `ui/cli.go`)

*   **Interacción con Usuario:** Proporciona el menú principal y maneja la entrada del usuario.
*   **Visualización:**
    *   Muestra el estado general (red, programas activos, hora).
    *   Utiliza funciones `handle...` para cada opción del menú.
    *   Llama a `ui.GenerateProgramStatusOutput` para mostrar la tabla de estado de programas (con colores).
    *   Muestra otras vistas (transacciones, tareas) con formato y colores ANSI.
*   **Acciones Manuales:** Permite disparar manualmente el cálculo o la ejecución de pagos para un programa seleccionado.
*   **Visualización de Logs:** Muestra las últimas líneas del archivo de log actual, intentando limpiarlas y colorearlas por nivel.

### 8. Vigilancia de Configuración en Tiempo Real (`main.go#watchConfig`, `main.go#reloadConfigAndReschedule`)

*   **Actualización Dinámica:** Permite modificar `config.json` mientras el sistema está en ejecución, y los cambios se aplican casi instantáneamente.
*   **Mecanismo:** En lugar de revisar periódicamente (polling), el sistema ahora utiliza un *watcher* del sistema de archivos (`fsnotify`) que monitorea `config.json` directamente.
*   **Proceso:**
    1.  Cuando el watcher detecta que `config.json` ha sido modificado (guardado).
    2.  Espera un breve instante (debounce) para evitar múltiples recargas si el archivo se guarda rápidamente varias veces.
    3.  Llama a la función `reloadConfigAndReschedule`.
    4.  Esta función lee el nuevo `config.json`.
    5.  Compara la nueva configuración con la que está en memoria.
    6.  Si hay diferencias significativas:
        *   Actualiza la configuración en `globalAppCtx`, `Calculator` y `PayoutExecutor`.
        *   Detiene todas las tareas programadas actuales.
        *   Reinicia el planificador y vuelve a llamar a `scheduleTasks` para agendar las tareas según la *nueva* configuración.
        *   Registra el evento en los logs.
    7.  Si no hay diferencias (ej: solo se cambió el espaciado), lo registra y no hace nada más.
*   **Beneficio:** Elimina la necesidad de la tarea `config_poll` y reduce el ruido en los logs, reaccionando más rápidamente a los cambios.

### 9. Logging (`main.go#setupLogging`)

*   Utiliza `logrus` para registrar eventos.
*   Configura la salida para que vaya tanto a la consola (con colores) como a un archivo en `./logs/` con timestamp en el nombre (ej: `rewards_2025-07-05_16-00-00.log`).
*   El nivel de log por defecto es `DebugLevel`.

## Detalle del Archivo `config.json`

Este archivo es crucial para definir cómo opera el sistema. A continuación se detalla cada campo:

```json
{
  "network": "testnet", // o "public"
  "horizon_url": "https://horizon-testnet.stellar.org/", // URL del servidor Horizon
  "reward_programs": [ // Array de programas de recompensa
    {
      // --- Identificación del Programa ---
      "program_id": "xshibt-lp-rewards-testnet", // Identificador único interno (string)
      "project_name": "XSHIBT LP Rewards testnet", // Nombre descriptivo para mostrar en UI/logs (string)
      "type": "liquidity_pool", // Tipo de programa: "liquidity_pool" o "holding" (string)

      // --- Activos Involucrados ---
      // "target_asset": { ... }, // Solo para type="holding". Define el activo a monitorear.
      "reward_asset": { // El activo que se entrega como recompensa (object)
        "code": "XSHIBT", // Código del activo (string). Para XLM nativo, usar "XLM".
        "issuer": "GCDXJRAX7IBGW63GLSR53AZADX53AP2FSMZSWT7BP7BRWGANFEUYPV7X" // Clave pública del emisor (string). Dejar vacío "" o null para XLM nativo.
      },

      // --- Cuenta de Distribución ---
      "distribution_account_public_key": "GAYES36VZUWL437CC2IIJ7OUCWYWESEOJ6GITMTCHEF6OOYWIUNBKVXI", // Clave pública de la cuenta que enviará los pagos (string)
      "distribution_account_secret_key": "SCNYRRCYBGTVB2MP3DGYWFUUQNUCDLYKSFNNFBS5GCG6YNMCW2ECUN6F", // !!! CLAVE SECRETA !!! Manejar con extremo cuidado. (string)

      // --- Control y Frecuencia ---
      "is_active": true, // Activa o desactiva todo el programa (boolean: true/false)
      "calculation_frequency": "@every 1m", // Frecuencia de cálculo. Formato gocron: "@every <duración>" (e.g., "30s", "1m", "1h"), o expresión cron (e.g., "0 0 * * *"). (string)
      "payout_frequency": "@every 1m", // Frecuencia de pago. Mismo formato que calculation_frequency. (string)

      // --- Detalles del Pago ---
      "memo": "entrega", // Memo opcional para las transacciones de pago (string, max 28 bytes)
      "total_reward_amount_per_payout": "2", // Monto TOTAL del reward_asset a distribuir en cada ciclo de pago (string para precisión)
      // "reward_pool_amount": "2", // (Opcional/Alternativo) Podría usarse para definir un pool total del cual se deduce en cada pago. No parece usarse activamente en el cálculo actual basado en total_reward_amount_per_payout.

      // --- Configuración Específica por Tipo ---
      "liquidity_program": { // Configuración si type="liquidity_pool" (object)
        "enabled": true, // Habilita/deshabilita específicamente la lógica LP (boolean)
        "min_lp_balance": "1", // Saldo mínimo de shares del pool que debe tener un participante (string para precisión)
        // "pool_id": "...", // (Opcional) ID del pool de liquidez. Si se omite, se construye a partir de pool_assets. (string)
        "pool_assets": [ // (Requerido si pool_id se omite) Array de los dos assets que componen el pool (array de objects Asset)
          { "code": "XSHIBT", "issuer": "GCDXJRAX7IBGW63GLSR53AZADX53AP2FSMZSWT7BP7BRWGANFEUYPV7X" },
          { "code": "XLM", "issuer": "" } // XLM Nativo
        ]
      },
      "holding_program": { // Configuración si type="holding" (object)
        "enabled": true, // Habilita/deshabilita específicamente la lógica Holding (boolean)
        "min_balance": 0, // Saldo mínimo del target_asset que debe tener un participante (number)
        "duration_days": 0 // (Opcional/Futuro) Días mínimos que se debe mantener el saldo. Lógica actual podría no implementarla completamente. (number)
        // "target_asset" se define a nivel de programa para holding
      }
    },
    // ... (más objetos de reward_programs) ...
  ]
}
```

**Explicación Detallada de Campos:**

*   **`network`**: (string) Define la red Stellar a la que se conectará el sistema.
    *   Opciones: `"public"` (red principal), `"testnet"` (red de pruebas).
*   **`horizon_url`**: (string) La URL completa del servidor Horizon API para la red especificada.
    *   Ejemplo Testnet: `"https://horizon-testnet.stellar.org/"`
    *   Ejemplo Public: `"https://horizon.stellar.org/"`
*   **`reward_programs`**: (array) Una lista que contiene la configuración de cada programa de recompensas individual. Cada elemento del array es un objeto.
    *   **`program_id`**: (string) Un identificador único interno para este programa. Usado para logs, caché, etc. No debe repetirse.
    *   **`project_name`**: (string) Un nombre legible para humanos que describe el programa. Se usa en la interfaz y logs.
    *   **`type`**: (string) Especifica el tipo de recompensa.
        *   Opciones: `"holding"`, `"liquidity_pool"`. Determina qué lógica de cálculo se usa y qué sección de configuración (`holding_program` o `liquidity_program`) es relevante.
    *   **`target_asset`**: (object, **solo si `type` es `"holding"`**) Define el activo que los usuarios deben mantener.
        *   `code`: (string) El código del activo (ej: "USDC", "XSHIBT").
        *   `issuer`: (string) La clave pública de la cuenta emisora del activo.
    *   **`reward_asset`**: (object) Define el activo que se usará para pagar las recompensas.
        *   `code`: (string) Código del activo de recompensa. Usar `"XLM"` para el activo nativo.
        *   `issuer`: (string) Emisor del activo de recompensa. Usar `""` (string vacío) o `null` si `code` es `"XLM"`.
    *   **`distribution_account_public_key`**: (string) La clave pública (dirección G...) de la cuenta Stellar que realizará los pagos. Esta cuenta debe tener suficientes fondos del `reward_asset` y XLM para las tasas de transacción.
    *   **`distribution_account_secret_key`**: (string) **¡SECRETO CRÍTICO!** La clave secreta (que empieza con S...) de la cuenta de distribución. Es necesaria para firmar las transacciones de pago. **NUNCA COMPARTAS ESTA CLAVE NI LA SUBAS A REPOSITORIOS PÚBLICOS.** Considera cargarla desde variables de entorno o un sistema de gestión de secretos en producción.
    *   **`excluded_accounts`**: (array de strings, opcional) Una lista de claves públicas (direcciones G...) que deben ser excluidas de recibir recompensas en este programa, además de la propia cuenta de distribución que se excluye automáticamente. Dejar vacío `[]` si no hay exclusiones adicionales.
    *   **`is_active`**: (boolean) Controla si todo el programa está activo (`true`) o inactivo (`false`). Si es `false`, no se ejecutarán ni cálculos ni pagos para este programa, independientemente de las configuraciones `enabled` internas.
    *   **`calculation_frequency`**: (string) Define con qué frecuencia se ejecuta el cálculo de recompensas. Utiliza la sintaxis de `gocron`.
        *   Ejemplos: `"@every 30m"` (cada 30 minutos), `"@hourly"` (cada hora), `"@daily"` (a medianoche), `"0 18 * * *"` (expresión cron para las 6 PM todos los días).
    *   **`payout_frequency`**: (string) Define con qué frecuencia se intentan ejecutar los pagos de las recompensas calculadas y almacenadas en caché. Usa la misma sintaxis que `calculation_frequency`.
    *   **`memo`**: (string, opcional) Un texto corto (máximo 28 bytes) que se incluirá en cada transacción de pago. Puede ser útil para identificar los pagos en el explorador. Tipos comunes: `MEMO_TEXT`, `MEMO_ID`, `MEMO_HASH`. El sistema probablemente usa `MEMO_TEXT`.
    *   **`total_reward_amount_per_payout`**: (string) La cantidad total del `reward_asset` que se distribuirá entre *todos* los participantes elegibles en *cada* ciclo de pago definido por `payout_frequency`. Se usa como string para mantener la precisión decimal de Stellar.
    *   **`reward_pool_amount`**: (string, opcional/alternativo) Este campo existe en el ejemplo pero su uso en la lógica actual parece secundario respecto a `total_reward_amount_per_payout`. Podría representar un pool total de recompensas para el programa, pero el cálculo parece basarse en la distribución periódica definida por `total_reward_amount_per_payout`.
    *   **`liquidity_program`**: (object, **solo si `type` es `"liquidity_pool"`**) Contiene la configuración específica para recompensas de LP.
        *   `enabled`: (boolean) Activa (`true`) o desactiva (`false`) específicamente la lógica de recompensa LP para este programa. `is_active` a nivel de programa tiene prioridad.
        *   `min_lp_balance`: (string) La cantidad mínima de "shares" (participaciones) del pool de liquidez que un usuario debe poseer para ser elegible. Se usa como string para precisión.
        *   `pool_id`: (string, opcional) El ID hexadecimal de 64 caracteres del pool de liquidez Stellar. Si se proporciona, tiene prioridad sobre `pool_assets`.
        *   `pool_assets`: (array de objects Asset, **requerido si `pool_id` no se especifica**) Una lista que contiene exactamente dos objetos `Asset`, representando los dos activos que forman el pool. El sistema usará estos para calcular el `pool_id` si no se proporciona explícitamente. El orden no importa, el sistema los ordenará canónicamente.
    *   **`holding_program`**: (object, **solo si `type` es `"holding"`**) Contiene la configuración específica para recompensas por tenencia.
        *   `enabled`: (boolean) Activa (`true`) o desactiva (`false`) específicamente la lógica de recompensa por tenencia para este programa. `is_active` a nivel de programa tiene prioridad.
        *   `min_balance`: (number) La cantidad mínima del `target_asset` (definido a nivel de programa) que un usuario debe poseer para ser elegible.
        *   `duration_days`: (number, opcional/futuro) El número mínimo de días consecutivos que un usuario debe mantener el `min_balance`. La implementación actual de esta lógica podría necesitar revisión o no estar completamente funcional. Un valor de `0` probablemente desactiva este chequeo.

## Conclusión

El sistema ofrece una forma robusta y automatizada de gestionar programas de recompensas en Stellar. Su diseño modular permite extenderlo o modificarlo, y la configuración centralizada en `config.json` facilita la adaptación a diferentes necesidades de recompensa. La CLI proporciona las herramientas necesarias para el monitoreo y la intervención manual.
