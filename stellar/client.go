// client.go - Inicialización del cliente Horizon para Stellar
// Comentarios en español para claridad según las reglas
package stellar

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/munay/xshib-rewards-system/models"
	"github.com/sirupsen/logrus"
	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/keypair"
	"github.com/stellar/go/txnbuild"
)

const stellarExpertAPIBaseURL = "https://api.stellar.expert"

// HorizonClientGetter is a function type that returns a Horizon client
type HorizonClientGetter func() *horizonclient.Client

var (
	horizonClient       *horizonclient.Client
	horizonClientOnce   sync.Once
	networkPassphrase   string
	lastTransactionHash string // Almacena el último hash de transacción exitoso
)

// InitHorizonClient inicializa el cliente Horizon y la red
func InitHorizonClient(horizonURL string, network string) {
	horizonClientOnce.Do(func() {
		// Asegurar que la URL incluya el esquema https://
		if !strings.HasPrefix(horizonURL, "http") {
			horizonURL = "https://" + horizonURL
		}
		client := &horizonclient.Client{HorizonURL: horizonURL}
		horizonClient = client
		switch network {
		case "testnet":
			networkPassphrase = "Test SDF Network ; September 2015"
		case "public":
			networkPassphrase = "Public Global Stellar Network ; September 2015"
		default:
			logrus.Fatalf("Red Stellar desconocida: %s", network)
		}
		logrus.Infof("Cliente Horizon inicializado para %s (%s)", network, horizonURL)
	})
}

// GetHorizonClient retorna el cliente Horizon inicializado
func GetHorizonClient() *horizonclient.Client {
	if horizonClient == nil {
		logrus.Fatal("El cliente Horizon no está inicializado. Llama a InitHorizonClient primero.")
	}
	return horizonClient
}

// GetNetworkPassphrase retorna el passphrase de la red actual
func GetNetworkPassphrase() string {
	if networkPassphrase == "" {
		logrus.Fatal("El passphrase de la red no está inicializado. Llama a InitHorizonClient primero.")
	}
	return networkPassphrase
}

// SyncWithNetwork sincroniza el estado de pagos con la red Stellar
func SyncWithNetwork(payoutsCache *models.PayoutsCache) error {
	// Verificar transacciones pendientes en el cache
	pending := payoutsCache.GetPending()
	if len(pending) == 0 {
		return nil
	}

	client := GetHorizonClient()
	for _, txHash := range pending {
		// Verificar estado de la transacción
		txResp, err := client.TransactionDetail(txHash)
		if err != nil {
			return fmt.Errorf("error checking transaction %s: %w", txHash, err)
		}

		// Actualizar estado en el cache según el resultado
		if txResp.Successful {
			payoutsCache.MarkCompleted(txHash)
		} else {
			payoutsCache.MarkFailed(txHash)
		}
	}
	return nil
}

// SendTransaction builds, signs, and submits a transaction to the Stellar network.
// It takes the Horizon client, the source account's secret key, the operations, and an optional memo.
func SendTransaction(client *horizonclient.Client, sourceSecretKey string, operations []txnbuild.Operation, memoText string) error {
	sourceKp, err := keypair.ParseFull(sourceSecretKey)
	if err != nil {
		return fmt.Errorf("error parsing source secret key: %w", err)
	}

	// Fetch the source account for the sequence number.
	accountRequest := horizonclient.AccountRequest{AccountID: sourceKp.Address()}
	sourceAccount, err := client.AccountDetail(accountRequest)
	if err != nil {
		hErr := horizonclient.GetError(err)
		if hErr != nil {
			logrus.WithFields(logrus.Fields{
				"status": hErr.Problem.Status,
				"detail": hErr.Problem.Detail,
			}).Error("Horizon error fetching source account")
		}
		return fmt.Errorf("error fetching source account details: %w", err)
	}

	// Build the transaction.
	txParams := txnbuild.TransactionParams{
		SourceAccount:        &sourceAccount,
		IncrementSequenceNum: true,
		Operations:           operations,
		BaseFee:              txnbuild.MinBaseFee,                                               // Consider using dynamic fees.
		Preconditions:        txnbuild.Preconditions{TimeBounds: txnbuild.NewInfiniteTimeout()}, // Use infinite timeout for simplicity, or NewTimebounds(time.Now(), time.Now().Add(300*time.Second))
	}

	// Add memo if provided, trimming whitespace.
	if memoText != "" {
		trimmedMemo := strings.TrimSpace(memoText)
		if len(trimmedMemo) > 28 {
			// Log a warning if trimming still results in a long memo (shouldn't happen for "XSHIBTtest")
			logrus.WithFields(logrus.Fields{
				"original_memo": memoText,
				"trimmed_memo":  trimmedMemo,
				"length":        len(trimmedMemo),
				"account":       sourceAccount.AccountID,
			}).Warn("Trimmed memo text still exceeds 28 bytes")
			// Optionally, truncate or return an error here, but let's see if trimming fixes it first.
			// For now, we'll still try to use the trimmed memo.
		}
		txParams.Memo = txnbuild.MemoText(trimmedMemo)
		memoText = trimmedMemo // Update memoText for logging consistency
	}

	// Log the memo text and its length just before building
	logrus.WithFields(logrus.Fields{
		"memo_text": memoText, // Log the potentially trimmed memo
		"memo_len":  len(memoText),
		"account":   sourceAccount.AccountID,
	}).Info("Attempting to build transaction with memo")

	tx, err := txnbuild.NewTransaction(txParams)
	if err != nil {
		// Log the error specifically related to building
		logrus.WithFields(logrus.Fields{
			"memo_text": memoText,
			"memo_len":  len(memoText),
			"error":     err,
		}).Error("Failed to build transaction")
		return fmt.Errorf("error building transaction: %w", err)
	}

	tx, err = tx.Sign(GetNetworkPassphrase(), sourceKp)
	if err != nil {
		return fmt.Errorf("error signing transaction: %w", err)
	}

	txBase64, err := tx.Base64()
	if err != nil {
		return fmt.Errorf("error encoding transaction: %w", err)
	}

	resp, err := client.SubmitTransactionXDR(txBase64)
	if err != nil {
		logrus.WithError(err).Error("Error submitting transaction to Stellar network")
		return fmt.Errorf("error submitting transaction: %w", err)
	}

	// Guardar el hash de la transacción exitosa
	lastTransactionHash = resp.Hash
	logrus.WithField("tx_hash", resp.Hash).Info("Transaction submitted successfully")
	return nil
}

// GetLastTransactionHash retorna el hash de la última transacción exitosa enviada
func GetLastTransactionHash() string {
	return lastTransactionHash
}

// GetRecentTransactions obtiene las transacciones recientes de la red Stellar
// Si se proporciona network, obtiene transacciones generales de la red
func GetRecentTransactions(network string) ([]models.TransactionInfo, error) {
	// Verificar que el cliente Horizon esté inicializado
	if horizonClient == nil {
		logrus.Error("El cliente Horizon no está inicializado para obtener transacciones recientes")
		return nil, fmt.Errorf("el cliente Horizon no está inicializado, llama a InitHorizonClient primero")
	}

	logrus.WithField("network", network).Debug("Obteniendo transacciones recientes")
	client := GetHorizonClient()
	params := horizonclient.TransactionRequest{
		Order: horizonclient.OrderDesc,
		Limit: 5, // Obtener las últimas 5 transacciones para mostrar en CLI
	}

	txs, err := client.Transactions(params)
	if err != nil {
		hErr := horizonclient.GetError(err)
		if hErr != nil {
			logrus.WithFields(logrus.Fields{
				"status": hErr.Problem.Status,
				"detail": hErr.Problem.Detail,
			}).Error("Error de Horizon al obtener transacciones recientes")
		} else {
			logrus.WithError(err).Error("Error al obtener transacciones recientes")
		}
		return nil, fmt.Errorf("error fetching recent transactions: %w", err)
	}

	// Verificar si hay registros en la respuesta
	if len(txs.Embedded.Records) == 0 {
		logrus.Info("No se encontraron transacciones recientes")
		return []models.TransactionInfo{}, nil
	}

	// Convertir a nuestro modelo simplificado para mostrar en CLI
	result := make([]models.TransactionInfo, 0, len(txs.Embedded.Records))
	for _, tx := range txs.Embedded.Records {
		info := models.TransactionInfo{
			Hash:            tx.Hash,
			LedgerCloseTime: tx.LedgerCloseTime,
			Memo:            tx.Memo,
			Successful:      tx.Successful,
		}
		result = append(result, info)
	}

	logrus.WithField("count", len(result)).Info("Transacciones recientes obtenidas exitosamente")
	return result, nil
}

// Helper function to construct asset string for StellarExpert API
func formatAssetForStellarExpert(code, issuer string) string {
	if strings.ToUpper(code) == "XLM" && issuer == "" {
		return "XLM"
	}
	return fmt.Sprintf("%s-%s", code, issuer)
}

// GetStellarExpertAssetInfo fetches general information for a specific asset from StellarExpert API.
// It uses the /explorer/{network}/asset endpoint with a search parameter.
func GetStellarExpertAssetInfo(network, assetCode, assetIssuer string) (*models.StellarExpertAssetInfo, error) {
	if network != "public" && network != "testnet" {
		return nil, fmt.Errorf("invalid network specified for StellarExpert: %s. Use 'public' or 'testnet'", network)
	}

	assetStr := formatAssetForStellarExpert(assetCode, assetIssuer)
	// The endpoint /explorer/{network}/asset is a list endpoint.
	// We search for the specific asset.
	// StellarExpert API might return multiple matches if the search term is ambiguous,
	// but for a full asset_code-issuer_address, it should be specific.
	apiURL := fmt.Sprintf("%s/explorer/%s/asset?search=%s&limit=1", stellarExpertAPIBaseURL, network, url.QueryEscape(assetStr))

	logrus.WithFields(logrus.Fields{
		"url": apiURL,
	}).Debug("Fetching asset info from StellarExpert")

	httpClient := &http.Client{Timeout: 10 * time.Second}
	resp, err := httpClient.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("error making request to StellarExpert for asset info: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := ioutil.ReadAll(resp.Body)
		return nil, fmt.Errorf("StellarExpert API request for asset info failed with status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	bodyBytes, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("error reading response body from StellarExpert for asset info: %w", err)
	}

	var apiResponse models.StellarExpertListApiResponse
	if err := json.Unmarshal(bodyBytes, &apiResponse); err != nil {
		return nil, fmt.Errorf("error unmarshalling StellarExpert asset info response: %w. Body: %s", err, string(bodyBytes))
	}

	if apiResponse.Embedded == nil || len(apiResponse.Embedded.Records) == 0 {
		return nil, fmt.Errorf("no asset found on StellarExpert for %s on network %s", assetStr, network)
	}

	// Assuming the first record is the one we want, as we limited to 1 and searched specifically.
	return &apiResponse.Embedded.Records[0], nil
}

// GetStellarExpertAssetHolders fetches the list of holders for a specific asset from StellarExpert API.
// network: "public" or "testnet"
// assetCode: e.g., "XSHIB"
// assetIssuer: e.g., "G..."
// limit: number of records to return (max 200 for this endpoint as per typical Horizon-like limits, check SE docs if different)
// order: "asc" or "desc"
// cursor: paging token for next set of results
func GetStellarExpertAssetHolders(network, assetCode, assetIssuer string, limit int, order string, cursor string) (*models.StellarExpertAssetHoldersApiResponse, error) {
	if network != "public" && network != "testnet" {
		return nil, fmt.Errorf("invalid network specified for StellarExpert: %s. Use 'public' or 'testnet'", network)
	}

	assetStr := formatAssetForStellarExpert(assetCode, assetIssuer)
	apiURL := fmt.Sprintf("%s/explorer/%s/asset/%s/holders", stellarExpertAPIBaseURL, network, assetStr)

	// Build query parameters
	queryParams := url.Values{}
	if limit > 0 {
		queryParams.Add("limit", fmt.Sprintf("%d", limit))
	}
	if order != "" {
		queryParams.Add("order", order)
	}
	if cursor != "" {
		queryParams.Add("cursor", cursor)
	}

	if len(queryParams) > 0 {
		apiURL = fmt.Sprintf("%s?%s", apiURL, queryParams.Encode())
	}

	logrus.WithFields(logrus.Fields{
		"url": apiURL,
	}).Debug("Fetching asset holders from StellarExpert")

	httpClient := &http.Client{Timeout: 10 * time.Second}
	resp, err := httpClient.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("error making request to StellarExpert for asset holders: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := ioutil.ReadAll(resp.Body)
		return nil, fmt.Errorf("StellarExpert API request for asset holders failed with status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	bodyBytes, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("error reading response body from StellarExpert for asset holders: %w", err)
	}

	var apiResponse models.StellarExpertAssetHoldersApiResponse
	if err := json.Unmarshal(bodyBytes, &apiResponse); err != nil {
		// Log the body for debugging if unmarshalling fails
		logrus.WithFields(logrus.Fields{
			"error": err,
			"body":  string(bodyBytes),
		}).Error("Failed to unmarshal StellarExpert asset holders response")
		return nil, fmt.Errorf("error unmarshalling StellarExpert asset holders response: %w", err)
	}

	return &apiResponse, nil
}

// GetLiquidityPools fetches liquidity pools from the Horizon API.
// It uses the horizonclient.Client for making the request.
// Parameters:
// - reserves: Comma-separated list of assets (e.g., "XLM,USDC:GA...")
// - account: Stellar account ID to filter pools by participation
// - cursor: Paging token
// - order: "asc" or "desc"
// - limit: Max number of records (1-200)
func GetLiquidityPools(reserves string, account string, cursor string, order string, limit uint) (models.HorizonLiquidityPoolsResponse, error) {
	client := GetHorizonClient() // Uses the initialized Horizon client
	if client == nil {
		return models.HorizonLiquidityPoolsResponse{}, fmt.Errorf("Horizon client not initialized")
	}

	logrus.WithFields(logrus.Fields{
		"reserves":    reserves,
		"account":     account,
		"cursor":      cursor,
		"order":       order,
		"limit":       limit,
		"horizon_url": client.HorizonURL,
	}).Debug("Fetching liquidity pools from Horizon")

	// The horizonclient.Client.LiquidityPools() method directly returns the unmarshalled response.
	// However, the standard library `horizonclient.LiquidityPoolsResponse` is slightly different
	// from what we defined in `models.HorizonLiquidityPoolsResponse` (e.g. our `Links` struct).
	// For consistency with the user's example and to use our defined models,
	// we will construct the URL and make a raw HTTP request, then unmarshal into our models.
	// This gives more control if the library's struct doesn't perfectly match or if we need raw body.

	// Construct the request URL
	reqURL, err := url.Parse(client.HorizonURL + "/liquidity_pools")
	if err != nil {
		return models.HorizonLiquidityPoolsResponse{}, fmt.Errorf("error parsing base Horizon URL: %w", err)
	}

	queryParams := url.Values{}
	if reserves != "" {
		queryParams.Add("reserves", reserves)
	}
	if account != "" {
		queryParams.Add("account", account)
	}
	if cursor != "" {
		queryParams.Add("cursor", cursor)
	}
	if order != "" {
		queryParams.Add("order", order)
	}
	if limit > 0 {
		queryParams.Add("limit", fmt.Sprintf("%d", limit))
	}
	reqURL.RawQuery = queryParams.Encode()

	logrus.WithField("url", reqURL.String()).Debug("Constructed Liquidity Pools API URL")

	// Use a standard HTTP client for this specific request to unmarshal into our custom structs
	httpClient := &http.Client{Timeout: 20 * time.Second} // Increased timeout for potentially larger responses
	httpReq, err := http.NewRequest("GET", reqURL.String(), nil)
	if err != nil {
		return models.HorizonLiquidityPoolsResponse{}, fmt.Errorf("error creating HTTP request for liquidity pools: %w", err)
	}
	httpReq.Header.Add("Accept", "application/json")

	httpResp, err := httpClient.Do(httpReq)
	if err != nil {
		return models.HorizonLiquidityPoolsResponse{}, fmt.Errorf("error making HTTP request to Horizon for liquidity pools: %w", err)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		bodyBytes, _ := ioutil.ReadAll(httpResp.Body)
		return models.HorizonLiquidityPoolsResponse{}, fmt.Errorf("Horizon API request for liquidity pools failed with status %d: %s", httpResp.StatusCode, string(bodyBytes))
	}

	bodyBytes, err := ioutil.ReadAll(httpResp.Body)
	if err != nil {
		return models.HorizonLiquidityPoolsResponse{}, fmt.Errorf("error reading response body from Horizon for liquidity pools: %w", err)
	}

	var poolsResponse models.HorizonLiquidityPoolsResponse
	if err := json.Unmarshal(bodyBytes, &poolsResponse); err != nil {
		logrus.WithFields(logrus.Fields{
			"error": err,
			"body":  string(bodyBytes),
		}).Error("Failed to unmarshal Horizon liquidity pools response")
		return models.HorizonLiquidityPoolsResponse{}, fmt.Errorf("error unmarshalling Horizon liquidity pools response: %w", err)
	}

	return poolsResponse, nil
}

// GetLiquidityPoolByID fetches a specific liquidity pool by its ID from the Horizon API.
func GetLiquidityPoolByID(liquidityPoolID string) (*models.HorizonLiquidityPool, error) {
	client := GetHorizonClient() // Uses the initialized Horizon client
	if client == nil {
		return nil, fmt.Errorf("Horizon client not initialized")
	}

	if liquidityPoolID == "" {
		return nil, fmt.Errorf("liquidity_pool_id cannot be empty")
	}

	reqURLString := fmt.Sprintf("%s/liquidity_pools/%s", client.HorizonURL, liquidityPoolID)
	logrus.WithField("url", reqURLString).Debug("Fetching specific liquidity pool from Horizon")

	// Use a standard HTTP client for this specific request to unmarshal into our custom structs
	httpClient := &http.Client{Timeout: 10 * time.Second}
	httpReq, err := http.NewRequest("GET", reqURLString, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating HTTP request for liquidity pool by ID: %w", err)
	}
	httpReq.Header.Add("Accept", "application/json")

	httpResp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("error making HTTP request to Horizon for liquidity pool by ID: %w", err)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		bodyBytes, _ := ioutil.ReadAll(httpResp.Body)
		// Check for 404 specifically
		if httpResp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("Horizon API: Liquidity pool with ID '%s' not found (status 404): %s", liquidityPoolID, string(bodyBytes))
		}
		return nil, fmt.Errorf("Horizon API request for liquidity pool by ID failed with status %d: %s", httpResp.StatusCode, string(bodyBytes))
	}

	bodyBytes, err := ioutil.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("error reading response body from Horizon for liquidity pool by ID: %w", err)
	}

	var poolResponse models.HorizonLiquidityPool // Expecting a single pool object, not a list response
	if err := json.Unmarshal(bodyBytes, &poolResponse); err != nil {
		logrus.WithFields(logrus.Fields{
			"error": err,
			"body":  string(bodyBytes),
		}).Error("Failed to unmarshal Horizon liquidity pool by ID response")
		return nil, fmt.Errorf("error unmarshalling Horizon liquidity pool by ID response: %w", err)
	}

	return &poolResponse, nil
}
