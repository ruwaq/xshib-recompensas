# Stellar Go SDK Documentation

## TITLE: Build and Submit Stellar Create Account Transaction in Go
DESCRIPTION: This snippet demonstrates how to use the `txnbuild` and `horizonclient` libraries to create a Stellar transaction that creates and funds a new account. It covers fetching the source account's sequence number, adding an operation, signing the transaction with a keypair, and submitting the signed transaction to the Stellar TestNet via a Horizon client.
SOURCE: https://github.com/stellar/go/blob/master/txnbuild/README.md#_snippet_0

LANGUAGE: Go
CODE:
```go
import (
    "log"

    "github.com/stellar/go/clients/horizonclient"
    "github.com/stellar/go/keypair"
    "github.com/stellar/go/network"
    "github.com/stellar/go/txnbuild"
)

// Make a keypair for a known account from a secret seed
kp, _ := keypair.Parse("SBPQUZ6G4FZNWFHKUWC5BEYWF6R52E3SEP7R3GWYSM2XTKGF5LNTWW4R")

// Get the current state of the account from the network
client := horizonclient.DefaultTestNetClient
ar := horizonclient.AccountRequest{AccountID: kp.Address()}
sourceAccount, err := client.AccountDetail(ar)
if err != nil {
    log.Fatalln(err)
}

// Build an operation to create and fund a new account
op := txnbuild.CreateAccount{
    Destination: "GCCOBXW2XQNUSL467IEILE6MMCNRR66SSVL4YQADUNYYNUVREF3FIV2Z",
    Amount:      "10",
}

// Construct the transaction that holds the operations to execute on the network
tx, err := txnbuild.NewTransaction(
    txnbuild.TransactionParams{
        SourceAccount:        &sourceAccount,
        IncrementSequenceNum: true,
        Operations:           []txnbuild.Operation{&op},
        BaseFee:              txnbuild.MinBaseFee,
        Timebounds:           txnbuild.NewTimeout(300),
    },
)
if err != nil {
    log.Fatalln(err)
}

// Sign the transaction
tx, err = tx.Sign(network.TestNetworkPassphrase, kp.(*keypair.Full))
if err != nil {
    log.Fatalln(err)
}

// Get the base 64 encoded transaction envelope
txe, err := tx.Base64()
if err != nil {
    log.Fatalln(err)
}

// Send the transaction to the network
resp, err := client.SubmitTransactionXDR(txe)
if err != nil {
    log.Fatalln(err)
}
```

----------------------------------------

## TITLE: Query Offers with Filters using Stellar Go SDK
DESCRIPTION: Demonstrates how to use the `horizonclient.Offers` method with the newly added filters: `Seller`, `Selling`, and `Buying`. It constructs an `OfferRequest` to filter offers based on account and asset criteria.
SOURCE: https://github.com/stellar/go/blob/master/clients/horizonclient/CHANGELOG.md#_snippet_4

LANGUAGE: go
CODE:
```go
	offerRequest = horizonclient.OfferRequest{
		Seller:  "GCLWGQPMKXQSPF776IU33AH4PZNOOWNAWGGKVTBQMIC5IMKUNP3E6NVU",
		Selling: "COP:GCLWGQPMKXQSPF776IU33AH4PZNOOWNAWGGKVTBQMIC5IMKUNP3E6NVU",
		Buying:  "EUR:GCLWGQPMKXQSPF776IU33AH4PZNOOWNAWGGKVTBQMIC5IMKUNP3E6NVU",
		Order:   horizonclient.OrderDesc,
	}
	offers, err = client.Offers(offerRequest)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Print(offers)
```

----------------------------------------

## TITLE: Create and Fund Stellar TestNet Account (Go)
DESCRIPTION: This Go code snippet demonstrates the process of creating and funding accounts on the Stellar TestNet. It generates a new keypair, uses the friendbot service to fund the initial account, retrieves the account details, generates a second keypair, constructs a 'CreateAccount' operation, builds and signs a transaction containing this operation, and finally submits the transaction to the Horizon server.
SOURCE: https://github.com/stellar/go/blob/master/docs/reference/examples.md#_snippet_0

LANGUAGE: go
CODE:
```go
package main

import (
	"log"

	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/keypair"
	"github.com/stellar/go/network"
	"github.com/stellar/go/txnbuild"
)

func main() {
	// Generate a new randomly generated address
	pair, err := keypair.Random()
	if err != nil {
		log.Fatal(err)
	}
	log.Println("Seed 0:", pair.Seed())
	log.Println("Address 0:", pair.Address())

	// Create and fund the address on TestNet, using friendbot
	client := horizonclient.DefaultTestNetClient
	client.Fund(pair.Address())

	// Get information about the account we just created
	accountRequest := horizonclient.AccountRequest{AccountID: pair.Address()}
	hAccount0, err := client.AccountDetail(accountRequest)
	if err != nil {
		log.Fatal(err)
	}

	// Generate a second randomly generated address
	kp1, err := keypair.Random()
	if err != nil {
		log.Fatal(err)
	}
	log.Println("Seed 1:", kp1.Seed())
	log.Println("Address 1:", kp1.Address())

	// Construct the operation
	createAccountOp := txnbuild.CreateAccount{
		Destination: kp1.Address(),
		Amount:      "10",
	}

	// Construct the transaction that will carry the operation
	txParams := txnbuild.TransactionParams{
		SourceAccount:        &hAccount0,
		IncrementSequenceNum: true,
		Operations:           []txnbuild.Operation{&createAccountOp},
		Timebounds:           txnbuild.NewTimeout(300),
		BaseFee:              100,
	}
	tx, _ := txnbuild.NewTransaction(txParams)

	// Sign the transaction, and base 64 encode its XDR representation
	signedTx, _ := tx.Sign(network.TestNetworkPassphrase, pair)
	txeBase64, _ := signedTx.Base64()
	log.Println("Transaction base64: ", txeBase64)

	// Submit the transaction
	resp, err := client.SubmitTransactionXDR(txeBase64)
	if err != nil {
		hError := err.(*horizonclient.Error)
		log.Fatal("Error submitting transaction:", hError.Problem)
	}

	log.Println("\nTransaction response: ", resp)
}
```

----------------------------------------

## TITLE: Configuring Captive Stellar-Core Backend with Testnet Defaults (Go)
DESCRIPTION: This snippet shows how to create the configuration (`config`) required for the Captive Stellar-Core backend. It uses default history archive URLs and network passphrase for the SDF testnet, creates a `CaptiveCoreToml` configuration, and then constructs the `CaptiveCoreConfig` object, including the path to the `stellar-core` binary. It relies on a `panicIf` helper function for error handling.
SOURCE: https://github.com/stellar/go/blob/master/ingest/README.md#_snippet_1

LANGUAGE: Go
CODE:
```go
archiveURLs := network.TestNetworkhistoryArchiveURLs
networkPassphrase := network.TestNetworkPassphrase
captiveCoreToml, err := ledgerbackend.NewCaptiveCoreToml(
	ledgerbackend.CaptiveCoreTomlParams{
		NetworkPassphrase:  networkPassphrase,
		HistoryArchiveURLs: archiveURLs,
		},
	})
panicIf(err)

config := ledgerbackend.CaptiveCoreConfig{
	// Change these based on your environment:
	BinaryPath:         "/usr/bin/stellar-core",
	NetworkPassphrase:  networkPassphrase,
	HistoryArchiveURLs: archiveURLs,
	Toml:               captiveCoreToml,
}
```

----------------------------------------

## TITLE: Building and Signing a Stellar Transaction in Go
DESCRIPTION: Demonstrates the new workflow for creating and signing a Stellar transaction using the `txnbuild` package in Go, introduced in v3.0.0. It shows how to initialize a transaction with a source account, operations (like Payment), base fee, and timebounds, and then sign it with a keypair. It highlights the use of `NewTransaction` and the `Sign` method.
SOURCE: https://github.com/stellar/go/blob/master/txnbuild/CHANGELOG.md#_snippet_2

LANGUAGE: Go
CODE:
```go
	kp := keypair.MustParse("SBPQUZ6G4FZNWFHKUWC5BEYWF6R52E3SEP7R3GWYSM2XTKGF5LNTWW4R")
	client := horizonclient.DefaultTestNetClient
	ar := horizonclient.AccountRequest{AccountID: kp.Address()}
	sourceAccount, err := client.AccountDetail(ar)
	check(err)

	op := txnbuild.Payment{
		Destination: "GCCOBXW2XQNUSL467IEILE6MMCNRR66SSVL4YQADUNYYNUVREF3FIV2Z",
		Amount:      "10",
		Asset:       NativeAsset{},
	}

	tx, err := txnbuild.NewTransaction(
		txnbuild.TransactionParams{
			SourceAccount:        &sourceAccount,
			// If IncrementSequenceNum is true, NewTransaction() will call `sourceAccount.IncrementSequenceNumber()`
			// to obtain the sequence number for the transaction.
			// If IncrementSequenceNum is false, NewTransaction() will call `sourceAccount.GetSequenceNumber()`
			// to obtain the sequence number for the transaction.
			IncrementSequenceNum: true,
			Operations:           []Operation{&op},
			BaseFee:              MinBaseFee,
			Timebounds:           NewInfiniteTimeout(),
		},
	)
	check(err)

	tx, err = tx.Sign(network.TestNetworkPassphrase, kp.(*keypair.Full))
```

----------------------------------------

## TITLE: Define and Prepare Ledger Range - Stellar Ingestion - Go
DESCRIPTION: Specifies the starting ledger sequence (excluding genesis) and the total number of ledgers to process. Constructs a bounded ledger range object. Calls the backend's `PrepareRange` method to make the specified ledger range available for reading, which might take time depending on the backend and range size.
SOURCE: https://github.com/stellar/go/blob/master/ingest/README.md#_snippet_4

LANGUAGE: Go
CODE:
```go
	// Prepare a range to be ingested:
	var startingSeq uint32 = 2 // can't start with genesis ledger
	var ledgersToRead uint32 = 10000

	fmt.Printf("Preparing range (%d ledgers)...\n", ledgersToRead)
	ledgerRange := backends.BoundedRange(startingSeq, startingSeq+ledgersToRead)
	err = backend.PrepareRange(ctx, ledgerRange)
	panicIf(err)
```

----------------------------------------

## TITLE: Query Accounts with Filters using Stellar Go SDK
DESCRIPTION: Shows how to retrieve accounts from Horizon using the `horizonclient.Accounts` method, specifically demonstrating how to filter results by a `Signer` account ID. It sets up an `AccountsRequest` and executes the query.
SOURCE: https://github.com/stellar/go/blob/master/clients/horizonclient/CHANGELOG.md#_snippet_5

LANGUAGE: go
CODE:
```go
	client := horizonclient.DefaultPublicNetClient
	accountID := "GCLWGQPMKXQSPF776IU33AH4PZNOOWNAWGGKVTBQMIC5IMKUNP3E6NVU"
	accountsRequest := horizonclient.AccountsRequest{Signer: accountID}
	account, err := client.Accounts(accountsRequest)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Print(account)
```

----------------------------------------

## TITLE: Loading Stellar Account Details using horizonclient in Go
DESCRIPTION: This snippet demonstrates how to initialize the default public network client, create an account request using an account ID, and fetch the account details from the Stellar network using the `AccountDetail` method. It requires the `github.com/stellar/go/clients/horizonclient` package.
SOURCE: https://github.com/stellar/go/blob/master/clients/horizonclient/README.md#_snippet_0

LANGUAGE: Go
CODE:
```go
...\nimport hClient "github.com/stellar/go/clients/horizonclient"\n...\n\n// Use the default pubnet client\nclient := hClient.DefaultPublicNetClient\n\n// Create an account request\naccountRequest := hClient.AccountRequest{AccountID: "GCLWGQPMKXQSPF776IU33AH4PZNOOWNAWGGKVTBQMIC5IMKUNP3E6NVU"}\n\n// Load the account detail from the network\naccount, err := client.AccountDetail(accountRequest)\nif err != nil {\n    fmt.Println(err)\n    return\n}\n// Account contains information about the stellar account\nfmt.Print(account)
```

----------------------------------------

## TITLE: Query Liquidity Pools by Account (HTTP Endpoint)
DESCRIPTION: Adds a new HTTP endpoint to the Horizon API that allows querying for all liquidity pools an account is currently participating in. This provides a direct way to find an account's liquidity pool positions.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/CHANGELOG.md#_snippet_6

LANGUAGE: HTTP
CODE:
```
/liquidity_pools?account={account_id}
```

----------------------------------------

## TITLE: Example Claimable Balance Response - JSON
DESCRIPTION: This JSON snippet shows a sample response structure for the GET /claimable_balances/{id} endpoint in Stellar Horizon, illustrating the fields available for a claimable balance resource, including links, id, asset, amount, sponsor, last modified ledger, claimants, and paging token.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/CHANGELOG.md#_snippet_19

LANGUAGE: json
CODE:
```json
{
  "_links": {
    "self": {
      "href": "/claimable_balances/000000000102030000000000000000000000000000000000000000000000000000000000"
    }
  },
  "id": "000000000102030000000000000000000000000000000000000000000000000000000000",
  "asset": "native",
  "amount": "10.0000000",
  "sponsor": "GC3C4AKRBQLHOJ45U4XG35ESVWRDECWO5XLDGYADO6DPR3L7KIDVUMML",
  "last_modified_ledger": 123,
  "claimants": [
    {
      "destination": "GC3C4AKRBQLHOJ45U4XG35ESVWRDECWO5XLDGYADO6DPR3L7KIDVUMML",
      "predicate": {
        "unconditional": true
      }
    }
  ],
  "paging_token": "123-000000000102030000000000000000000000000000000000000000000000000000000000"
}
```

----------------------------------------

## TITLE: Updating Transaction Time Bounds with Preconditions (Go)
DESCRIPTION: This code snippet illustrates a breaking change introduced in version 10.0.0 to support Protocol 19 transaction preconditions. It shows how the direct `Timebounds` parameter in `TransactionParams` was replaced by a nested `TimeBounds` field within a new `Preconditions` struct.
SOURCE: https://github.com/stellar/go/blob/master/txnbuild/CHANGELOG.md#_snippet_0

LANGUAGE: diff
CODE:
```diff
 tx, err := NewTransaction(TransactionParams{
     SourceAccount: someAccount,
     // ... other parameters ...
-    Timebounds:    NewTimeout(5),
+    Preconditions: Preconditions{TimeBounds: NewTimeout(5)},
 })
```

----------------------------------------

## TITLE: Start Horizon Docker (Pubnet)
DESCRIPTION: Runs the start.sh script to build Horizon and start Docker containers for Horizon, Postgres, and optionally Core on the Stellar public network. This is useful for quickly spinning up services.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/internal/docs/GUIDE_FOR_DEVELOPERS.md#_snippet_1

LANGUAGE: Bash
CODE:
```bash
./services/horizon/docker/start.sh pubnet
```

----------------------------------------

## TITLE: Account Record Fields in Stellar Horizon JSON (Protocol 19)
DESCRIPTION: This snippet shows the two new optional fields added to account records in Stellar Horizon starting with Protocol 19. These fields, `sequence_ledger` and `sequence_time`, indicate the ledger number and time of the account's last action.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/CHANGELOG.md#_snippet_1

LANGUAGE: JSON
CODE:
```json
"sequence_ledger": 0, // uint32 ledger number
"sequence_time": "0"  // uint64 unix time in seconds, as a string
```

----------------------------------------

## TITLE: Including Failed Items in API Collections (GET Parameter) (Go)
DESCRIPTION: Shows the GET parameter used in collection endpoints to include failed transactions and operations in the results.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/CHANGELOG.md#_snippet_37

LANGUAGE: HTTP
CODE:
```
include_failed=true
```

----------------------------------------

## TITLE: Ingesting a Specific Ledger using Captive Stellar-Core Backend (Go)
DESCRIPTION: This snippet demonstrates how to initialize the Captive Stellar-Core backend, prepare a specific ledger range (in this case, a single ledger), retrieve the ledger data, and print its sequence number. It requires a `config` object for backend configuration and a `panicIf` helper function for error handling. The retrieved `ledger` is a raw `xdr.LedgerCloseMeta` object.
SOURCE: https://github.com/stellar/go/blob/master/ingest/README.md#_snippet_0

LANGUAGE: Go
CODE:
```go
package main

import (
	"context"
	"fmt"

	backends "github.com/stellar/go/ingest/ledgerbackend"
)

func main() {
	ctx := context.Background()
	backend, err := backends.NewCaptive(config)
	panicIf(err)
	defer backend.Close()

	// Prepare a single ledger to be ingested,
	err = backend.PrepareRange(ctx, backends.BoundedRange(123456, 123456))
	panicIf(err)

	// then retrieve it:
	ledger, err := backend.GetLedger(ctx, 123456)
	panicIf(err)

	// Now `ledger` is a raw `xdr.LedgerCloseMeta` object containing the
	// transactions contained within this ledger.
	fmt.Printf("\nHello, Sequence %d.\n", ledger.LedgerSequence())
}
```

----------------------------------------

## TITLE: HTTP Authorization Header Format - Bearer Token
DESCRIPTION: Specifies the expected format for the Authorization header when using a bearer token for authentication with the keystore service.
SOURCE: https://github.com/stellar/go/blob/master/services/keystore/spec.md#_snippet_0

LANGUAGE: plaintext
CODE:
```
Authorization: Bearer <token>
```

----------------------------------------

## TITLE: Configure History Archive URLs - Stellar Horizon
DESCRIPTION: This environment variable is required for Horizon to ingest state data from history archives. It should be set with a comma-separated list of history archive URLs. An example using placeholder archives is shown.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/internal/ingest/TESTING.md#_snippet_1

LANGUAGE: Shell
CODE:
```sh
HISTORY_ARCHIVE_URLS="archive1,archive2,archive3"
```

----------------------------------------

## TITLE: Connecting to a Stellar History Archive (Go)
DESCRIPTION: Establishes a connection to a Stellar history archive using the provided configuration details, including the archive URL, network passphrase, S3 region, and unsigned requests option. Handles potential connection errors.
SOURCE: https://github.com/stellar/go/blob/master/ingest/README.md#_snippet_9

LANGUAGE: Go
CODE:
```go
	// Open a history archive using our existing configuration details.
	historyArchive, err := historyarchive.Connect(
		config.HistoryArchiveURLs[0],	// assumes a CaptiveCoreConfig
		historyarchive.ConnectOptions{
			NetworkPassphrase: config.NetworkPassphrase,
			S3Region:          "us-west-1",
			UnsignedRequests:  false,
		},
	)
	panicIf(err)
```

----------------------------------------

## TITLE: Query Strict Send Paths using Stellar Go SDK
DESCRIPTION: Illustrates the usage of the `horizonclient.StrictSendPaths` method to find payment paths where the source amount is fixed. It constructs a `StrictSendPathsRequest` specifying source asset/amount and destination assets.
SOURCE: https://github.com/stellar/go/blob/master/clients/horizonclient/CHANGELOG.md#_snippet_2

LANGUAGE: go
CODE:
```go
	client := horizonclient.DefaultPublicNetClient
	// Find paths for USD->EUR
	pr := horizonclient.StrictSendPathsRequest{
		SourceAmount:      "20",
		SourceAssetCode:   "USD",
		SourceAssetIssuer: "GDUKMGUGDZQK6YHYA5Z6AY2G4XDSZPSZ3SW5UN3ARVMO6QSRDWP5YLEX",
		SourceAssetType:   horizonclient.AssetType4,
		DestinationAssets: "EURT:GAP5LETOV6YIE62YAM56STDANPRDO7ZFDBGSNHJQIYGGKSMOZAHOOS2S",
	}
	paths, err := client.StrictSendPaths(pr)
```

----------------------------------------

## TITLE: Fetch Offer Details by ID using Stellar Go SDK
DESCRIPTION: Shows how to retrieve a specific offer's details from the Stellar Horizon server using its unique ID via the `horizonclient.OfferDetails` method. It includes basic error handling and prints the retrieved offer.
SOURCE: https://github.com/stellar/go/blob/master/clients/horizonclient/CHANGELOG.md#_snippet_3

LANGUAGE: go
CODE:
```go
	client := horizonclient.DefaultPublicNetClient
	offer, err := client.OfferDetails("2")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Print(offer)
```

----------------------------------------

## TITLE: Read Transactions and Accumulate Statistics - Stellar Ingestion - Go
DESCRIPTION: Enters a loop to read transactions from the `LedgerTransactionReader` until the end of the ledger is reached (io.EOF). For each transaction, it extracts the envelope and checks the result. It increments the appropriate transaction counter (successful or failed) and adds the number of operations in the transaction to the corresponding operation counter.
SOURCE: https://github.com/stellar/go/blob/master/ingest/README.md#_snippet_6

LANGUAGE: Go
CODE:
```go
		// Read each transaction within the ledger, extract its operations, and
		// accumulate the statistics we're interested in.
		for {
			tx, err := txReader.Read()
			if err == io.EOF {
				break
			}
			panicIf(err)

			envelope := tx.Envelope
			operationCount := len(envelope.Operations())
			if tx.Result.Successful() {
				successfulTransactions++
				operationsInSuccessful += operationCount
			} else {
				failedTransactions++
				operationsInFailed += operationCount
			}
		}
	} // outer loop
```

----------------------------------------

## TITLE: Checking and Dropping Stellar Core Cursors (Shell)
DESCRIPTION: Provides shell commands using `curl` to interact with a Stellar Core process. The first command retrieves existing cursors, and the second command drops a specific cursor by its ID. This is necessary when upgrading Horizon to ensure legacy cursors are removed from the core process after the deprecation of automatic cursor updates.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/CHANGELOG.md#_snippet_0

LANGUAGE: Shell
CODE:
```sh
$ curl http://<captive_core_process_url:captive_core_process_port>/getcursor
# If there are no cursors reported, done, no need for any action
# If any horizon cursors exist they need to be dropped by id.
# By default horizon sets cursor id to "HORIZON" but if it was customized
# using the --cursor-name flag the id might be different
$ curl http://<captive_core_process_url:captive_core_process_port>/dropcursor?id=<reported_id_from_getcursor>
```

----------------------------------------

## TITLE: Query Strict Receive Paths using Stellar Go SDK
DESCRIPTION: Demonstrates how to use the `horizonclient.StrictReceivePaths` method to find payment paths where the destination amount is fixed. It initializes a `PathsRequest` with destination and source asset/account details and executes the query.
SOURCE: https://github.com/stellar/go/blob/master/clients/horizonclient/CHANGELOG.md#_snippet_1

LANGUAGE: go
CODE:
```go
	client := horizonclient.DefaultPublicNetClient
	// Find paths for XLM->NGN
	pr := horizonclient.PathsRequest{
		DestinationAccount:     "GCLWGQPMKXQSPF776IU33AH4PZNOOWNAWGGKVTBQMIC5IMKUNP3E6NVU",
		DestinationAmount:      "100",
		DestinationAssetCode:   "NGN",
		DestinationAssetIssuer: "GDZST3XVCDTUJ76ZAV2HA72KYQODXXZ5PTMAPZGDHZ6CS7RO7MGG3DBM",
		DestinationAssetType:   horizonclient.AssetType4,
		SourceAccount:          "GDZST3XVCDTUJ76ZAV2HA72KYQODXXZ5PTMAPZGDHZ6CS7RO7MGG3DBM",
	}
	paths, err := client.StrictReceivePaths(pr)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Print(paths)
```

----------------------------------------

## TITLE: Configuring Horizon Database Connections (Go)
DESCRIPTION: Lists new configuration parameters for controlling the maximum number of open and idle connections for both the Horizon and Core databases. The old `max-db-connections` parameter takes precedence if set.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/CHANGELOG.md#_snippet_29

LANGUAGE: Configuration
CODE:
```
horizon-db-max-open-connections
```

LANGUAGE: Configuration
CODE:
```
horizon-db-max-idle-connections
```

LANGUAGE: Configuration
CODE:
```
core-db-max-open-connections
```

LANGUAGE: Configuration
CODE:
```
core-db-max-idle-connections
```

----------------------------------------

## TITLE: Initializing BumpSequence Operation in Go
DESCRIPTION: This snippet demonstrates how to initialize a `BumpSequence` operation struct in Go. It specifically shows the change introduced in v6.0.0 where the `SourceAccount` field now accepts a string representation of the account ID instead of a different type, as part of a breaking change.
SOURCE: https://github.com/stellar/go/blob/master/txnbuild/CHANGELOG.md#_snippet_1

LANGUAGE: Go
CODE:
```go
bumpSequenceOp := txnbuild.BumpSequence{BumpTo: 100, SourceAccount: "GB56OJGSA6VHEUFZDX6AL2YDVG2TS5JDZYQJHDYHBDH7PCD5NIQKLSDO"}
```

----------------------------------------

## TITLE: Start Horizon Postgres Docker
DESCRIPTION: Starts the Horizon Postgres database as a Docker container using the specified docker-compose file. The database will be accessible on port 5432.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/internal/docs/GUIDE_FOR_DEVELOPERS.md#_snippet_5

LANGUAGE: Bash
CODE:
```bash
docker-compose -f ./services/horizon/docker/docker-compose.yml up -d horizon-postgres
```

----------------------------------------

## TITLE: Adding a Specific Go Dependency Version
DESCRIPTION: Adds a new dependency or updates an existing one to a specific version using go get. Replace <importpath> with the module path and <version> with the desired version tag, commit hash, or branch.
SOURCE: https://github.com/stellar/go/blob/master/DEVELOPING.md#_snippet_5

LANGUAGE: Shell
CODE:
```sh
go get <importpath>@<version>
```

----------------------------------------

## TITLE: Transaction Preconditions Object in Stellar Horizon JSON (Protocol 19)
DESCRIPTION: This snippet illustrates the new optional `preconditions` object added to transaction records in Stellar Horizon for Protocol 19. It contains various optional fields for defining timebounds, ledgerbounds, minimum account sequence conditions, and extra signers.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/CHANGELOG.md#_snippet_2

LANGUAGE: JSON
CODE:
```json
"preconditions": {
  "timebounds": {
    "min_time": "0",  // uint64 unix time in seconds, as a string
    "max_time": "0"   // as above
  },
  "ledgerbounds": {
    "min_ledger": 0,  // uint32 ledger number
    "max_ledger": 0   // as above
  },
  "min_account_sequence": "0",          // int64 sequence number, as a string
  "min_account_sequence_age": "0",      // uint64 unix time in seconds, as a string
  "min_account_sequence_ledger_gap": 0, // uint32 ledger count

  "extra_signers": [] // list of signers as StrKeys
}
```

----------------------------------------

## TITLE: Reingesting Horizon Database History (CLI)
DESCRIPTION: Initiates the process of re-ingesting historical data into the Stellar Horizon database. This is often required after schema changes or to populate new data fields.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/CHANGELOG.md#_snippet_51

LANGUAGE: shell
CODE:
```sh
horizon db reingest
```

----------------------------------------

## TITLE: Reading and Processing Ledger Entries from Checkpoint (Go)
DESCRIPTION: Iterates through ledger entries provided by the `CheckpointChangeReader`. Counts the total number of entries and specifically counts entries of type `ClaimableBalance` to determine their popularity. Prints the final counts.
SOURCE: https://github.com/stellar/go/blob/master/ingest/README.md#_snippet_11

LANGUAGE: Go
CODE:
```go
	entries, newCBs := 0, 0
	for {
		entry, err := reader.Read()
		if err == io.EOF {
			break
		}
		panicIf(err)

		entries++

		switch entry.Type {
		case xdr.LedgerEntryTypeClaimableBalance:
			newCBs++
		// these are included for completeness of the demonstration
		case xdr.LedgerEntryTypeAccount:
		case xdr.LedgerEntryTypeData:
		case xdr.LedgerEntryTypeTrustline:
		case xdr.LedgerEntryTypeOffer:
		default:
			panic(fmt.Errorf("Unknown type: %+v", entry.Type))
		}
	}

	fmt.Printf("%d/%d entries were claimable balances\n", newCBs, entries)
} // end of main()
```

----------------------------------------

## TITLE: Start Horizon Docker (Testnet)
DESCRIPTION: Runs the start.sh script to build Horizon and start Docker containers for Horizon, Postgres, and optionally Core on the Stellar test network. This is the default behavior if no parameter is supplied.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/internal/docs/GUIDE_FOR_DEVELOPERS.md#_snippet_3

LANGUAGE: Bash
CODE:
```bash
./services/horizon/docker/start.sh testnet
```

----------------------------------------

## TITLE: Tidying Go Module Files After Adding Dependencies
DESCRIPTION: Cleans up the go.mod and go.sum files after adding new dependencies. It removes unused dependencies and adds missing ones.
SOURCE: https://github.com/stellar/go/blob/master/DEVELOPING.md#_snippet_6

LANGUAGE: Shell
CODE:
```sh
go mod tidy
```

----------------------------------------

## TITLE: Configuring Stellar Horizon Datastore for GCS (TOML)
DESCRIPTION: Provides an example TOML configuration file for the Horizon datastore backend when importing data from Google Cloud Storage. It specifies the datastore type as 'GCS', sets the destination bucket path within GCS, and defines schema parameters like the number of ledgers per file and files per partition for organizing the remote data.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/internal/ingest/README.md#_snippet_1

LANGUAGE: TOML
CODE:
```toml
# Datastore Configuration
[datastore_config]
# Specifies the type of datastore.
# Currently, only Google Cloud Storage (GCS) is supported.
type = "GCS"

[datastore_config.params]
# The Google Cloud Storage bucket path for storing data, with optional subpaths for organization.
destination_bucket_path = "path/to/my/bucket"

[datastore_config.schema]
# Configuration for data organization of the remote files
ledgers_per_file = 1          # Number of ledgers stored in each file.
files_per_partition = 64000   # Number of files per partition/directory.

```

----------------------------------------

## TITLE: Wipe Docker Databases
DESCRIPTION: Shuts down Docker containers and removes associated volumes, effectively wiping the Stellar Core and Horizon databases. This is necessary when switching between different Stellar networks.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/internal/docs/GUIDE_FOR_DEVELOPERS.md#_snippet_4

LANGUAGE: Bash
CODE:
```bash
docker-compose down --remove-orphans -v
```

----------------------------------------

## TITLE: Action Required Response for SEP-8 Transaction Approval
DESCRIPTION: This JSON object indicates that the user must complete an external action (like KYC) before the transaction can be approved. It provides a URL, method, and required fields for the action.
SOURCE: https://github.com/stellar/go/blob/master/services/regulated-assets-approval-server/README.md#_snippet_10

LANGUAGE: json
CODE:
```json
{
  "status": "action_required",
  "message": "Payments exceeding 500.00 GOAT needs KYC approval. Please provide an email address.",
  "action_url": "https://example.com/kyc-status/cf4fe081-5b38-48b6-86ed-1bcfb7171c7d",
  "action_method": "POST",
  "action_fields": [
    "email_address"
  ]
}
```

----------------------------------------

## TITLE: Success Response for SEP-8 Transaction Approval
DESCRIPTION: This JSON object shows the response when a transaction is successfully approved and signed by the issuer without modification. The 'tx' field contains the signed transaction.
SOURCE: https://github.com/stellar/go/blob/master/services/regulated-assets-approval-server/README.md#_snippet_7

LANGUAGE: json
CODE:
```json
{
  "status": "success",
  "message": "Transaction is compliant and signed by the issuer.",
  "tx": "AAAAAgAAAAA0Nk3++mfFw4Is6OaUJTKe71XNtxdktcjGrPildK84xAAABdwAAJ3YAAAABwAAAAEAAAAAAAAAAAAAAABgXdapAAAAAAAAAAUAAAABAAAAAKo3U5g57mZuGKyGd8EFZlV5lkjDuHS5OXTj81I1g7yIAAAABwAAAAA0Nk3++mfFw4Is6OaUJTKe71XNtxdktcjGrPildK84xAAAAAJNWVVTRAAAAAAAAAAAAAABAAAAAQAAAACqN1OYOebuZm4YrIZ3wQVlV5lkjDuHS5OXTj81I1g7yIAAAAcAAAAAEZZVb/iufEW8M3P9k4tSLIrCwtN7nTSW5UMdrDy3w8oAAAACTVlVU0QAAAAAAAAAAAAAAQAAAAAAAAABAAAAABGWVW/4rnxFvDNz/ZOLUiyKwsLTe500luVDHaw8t8PKAAAAAk1ZVVNEAAAAAAAAAAAAAACqN1OYOebuZm4YrIZ3wQVlV5lkjDuHS5OXTj81I1g7yIAAAAEqnoiAAAAAAQAAAACqN1OYOebuZm4YrIZ3wQVmVXmWSMO4dLk5dOPzUjWDvIgAAAAHAAAAAEZZVb/iufEW8M3P9k4tSLIrCwtN7nTSW5UMdrDy3w8oAAAACTVlVU0QAAAAAAAAAAAAAAAAAAAEAAAAAqjdTmDnuZm4YrIZ3wQVmVXmWSMO4dLk5dOPzUjWDvIgAAAAHAAAAADQ2Tf76Z8XDgizo5pQlMp7vVc23F2S1yMas+KV0rzjEAAAAAk1ZVVNEAAAAAAAAAAAAAAAAAAAAAAAAATWDvIgAAABAxXindTDbKTpw9B+1aUdTOTE6CUF610A0ZL+ofBVSlcvHYadc3LfO/L4/V22h2FyHNt2ALwncmlEq+3hpojZDDQ=="
}
```

----------------------------------------

## TITLE: Running Stellar Ticker Docker Container (Persistent)
DESCRIPTION: Runs the 'ticker' Docker image, mapping port 8000 and mounting a local directory to the container's PostgreSQL data path (/opt/stellar/postgresql) to persist the database across container runs.
SOURCE: https://github.com/stellar/go/blob/master/services/ticker/README.md#_snippet_3

LANGUAGE: Shell
CODE:
```sh
docker run --rm -it -p "8000:8000" -v "/path/to/data/folder:/opt/stellar/postgresql" ticker
```

----------------------------------------

## TITLE: Shutdown All Docker Containers
DESCRIPTION: Shuts down all Docker containers defined in the specified docker-compose file and removes associated volumes to free up resources.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/internal/docs/GUIDE_FOR_DEVELOPERS.md#_snippet_6

LANGUAGE: Bash
CODE:
```bash
docker-compose -f ./services/horizon/docker/docker-compose.yml down --remove-orphans -v
```

----------------------------------------

## TITLE: Configure Federation Server for Single Account with Memo (TOML)
DESCRIPTION: Example TOML configuration (`federation.cfg`) for a Stellar Go Federation server using a single Stellar account for all transactions, relying on the memo field for user identification. It defines the server port, database connection, and a SQL query for forward federation lookup, omitting reverse lookup.
SOURCE: https://github.com/stellar/go/blob/master/services/federation/README.md#_snippet_1

LANGUAGE: TOML
CODE:
```toml
port = 8000

[database]
type = "postgres"
dsn = "postgres://user:password@host/dbname?sslmode=sslmode"

[queries]
federation = "SELECT username as memo, 'text' as memo_type, 'GD6WU64OEP5C4LRBH6NK3MHYIA2ADN6K6II6EXPNVUR3ERBXT4AN4ACD' as id FROM Users WHERE username = ? AND domain = ?"
# No entry for `reverse-federation` since a reverse-lookup isn't possible
```

----------------------------------------

## TITLE: Rejected Response for POST /kyc-status JSON
DESCRIPTION: JSON response returned by POST /kyc-status/{CALLBACK_ID} when the submitted KYC information is rejected, including a status and a specific error message.
SOURCE: https://github.com/stellar/go/blob/master/services/regulated-assets-approval-server/README.md#_snippet_14

LANGUAGE: json
CODE:
```json
{
  "status": "rejected",
  "error": "Your KYC was rejected and you're not authorized for operations above 500.00 GOAT."
}
```

----------------------------------------

## TITLE: Request Body for POST /kyc-status JSON
DESCRIPTION: JSON payload required for the POST /kyc-status/{CALLBACK_ID} endpoint to submit or update KYC information, typically containing the user's email address.
SOURCE: https://github.com/stellar/go/blob/master/services/regulated-assets-approval-server/README.md#_snippet_12

LANGUAGE: json
CODE:
```json
{
  "email_address": "foo@bar.com"
}
```

----------------------------------------

## TITLE: Defining PUT /keys Request Body in TypeScript
DESCRIPTION: Specifies the structure for the request body when using the PUT /keys endpoint. It requires a single field, `keysBlob`, which must contain base64-URL-encoded encrypted key data.
SOURCE: https://github.com/stellar/go/blob/master/services/keystore/spec.md#_snippet_7

LANGUAGE: typescript
CODE:
```typescript
interface PutKeysRequest {
	keysBlob: string;
}
```

----------------------------------------

## TITLE: Rejected Response for SEP-8 Transaction Approval
DESCRIPTION: This JSON object shows the response when a transaction is non-compliant and cannot be revised to meet the requirements. It includes a 'status' of 'rejected' and an 'error' message.
SOURCE: https://github.com/stellar/go/blob/master/services/regulated-assets-approval-server/README.md#_snippet_9

LANGUAGE: json
CODE:
```json
{
  "status": "rejected",
  "error": "There is one or more unauthorized operations in the provided transaction."
}
```

----------------------------------------

## TITLE: Migrating Horizon Database Schema Up (Go)
DESCRIPTION: Explains the command used to apply database schema migrations for Horizon. Notes that it can often be run without stopping the process.
SOURCE: https://github.com/stellar/go/blob/master/services/horizon/CHANGELOG.md#_snippet_32

LANGUAGE: Shell
CODE:
```sh
horizon db migrate up
```

----------------------------------------

## TITLE: Repair Stellar Archive Files (Shell)
DESCRIPTION: Uses the `stellar-archivist` command-line tool to repair a broken local Stellar archive by copying missing files from a healthy source archive.
SOURCE: https://github.com/stellar/go/blob/master/tools/stellar-archivist/README.md#_snippet_14

LANGUAGE: Shell
CODE:
```sh
$ stellar-archivist repair file://local-archive file://broken-archive
