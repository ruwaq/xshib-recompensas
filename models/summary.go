package models

import "time"

// PaymentDetail holds information about a single payment attempt.
type PaymentDetail struct {
	Recipient     string    `json:"recipient"`
	Amount        string    `json:"amount"`
	Asset         Asset     `json:"asset"` // Asset used for the payment
	Status        string    `json:"status"` // e.g., "SUCCESSFUL", "FAILED_PRE_SUBMISSION", "FAILED_IN_BATCH", "SKIPPED_ZERO_AMOUNT", "SKIPPED_NO_TRUSTLINE"
	FailureReason string    `json:"failure_reason,omitempty"`
	Timestamp     time.Time `json:"timestamp"` // Time of processing or batch submission
	BatchTxHash   string    `json:"batch_tx_hash,omitempty"` // Hash of the batch transaction this payment was part of
}

// TransactionBatchSummary holds information about a submitted Stellar transaction batch.
type TransactionBatchSummary struct {
	TransactionID     string          `json:"transaction_id"` // Stellar transaction hash
	Timestamp         time.Time       `json:"timestamp"`      // Time of submission
	ExplorerLink      string          `json:"explorer_link"`
	PaymentsAttempted []PaymentDetail `json:"payments_attempted"` // Details of payments included in this batch
	BatchStatus       string          `json:"batch_status"`       // e.g., "SUCCESS", "FAILED", "TIMEOUT_NEEDS_VERIFICATION"
	RawError          string          `json:"raw_error,omitempty"`  // Raw error message if the batch failed
}

// ProgramExecutionSummary holds overall statistics and information for a reward program's execution.
type ProgramExecutionSummary struct {
	ProgramID             string    `json:"program_id"`
	ProgramName           string    `json:"program_name,omitempty"` // User-friendly name if available
	RewardAsset           Asset     `json:"reward_asset"`
	Criteria              string    `json:"criteria,omitempty"`         // Description of reward criteria
	Status                string    `json:"status"`                     // e.g., "COMPLETED", "COMPLETED_WITH_ERRORS", "FAILED_PREFLIGHT"
	ExecutionStartTime    time.Time `json:"execution_start_time"`
	ExecutionEndTime      time.Time `json:"execution_end_time"`
	TotalAmountCalculated string    `json:"total_amount_calculated"`    // Sum of all payouts initially calculated for eligible participants
	TotalAmountDistributed string   `json:"total_amount_distributed"`   // Sum of successfully distributed amounts
	UniqueWalletsPaid     int       `json:"unique_wallets_paid"`
	TotalParticipantsConsidered int `json:"total_participants_considered"` // Count of all accounts/LPs initially fetched
	TotalParticipantsEligible int   `json:"total_participants_eligible"` // Count after initial filtering (e.g. min balance, not excluded)
	TotalPaymentsAttempted int      `json:"total_payments_attempted"` // Count of all payouts attempted for payment (incl. pre-submission failures by executor)
	TotalPaymentsSuccessful int     `json:"total_payments_successful"`
	TotalPaymentsFailed   int       `json:"total_payments_failed"`     // Includes pre-submission and in-batch failures by executor
	DetailsLink           string    `json:"details_link,omitempty"`    // Optional link for more program details
	UnclaimedTokensBurned string    `json:"unclaimed_tokens_burned,omitempty"`
	BurnTransactionID     string    `json:"burn_transaction_id,omitempty"`
	BurnStatus            string    `json:"burn_status,omitempty"` // e.g., "SUCCESSFUL", "FAILED_TRANSACTION", "NO_TOKENS_TO_BURN"
	BurnFailureReason     string    `json:"burn_failure_reason,omitempty"`
}

// BurnOperationSummary holds information about a token burn operation.
type BurnOperationSummary struct {
	TransactionID string    `json:"transaction_id,omitempty"`
	ExplorerLink  string    `json:"explorer_link,omitempty"`
	AmountBurned  string    `json:"amount_burned"`
	Asset         Asset     `json:"asset"` // Asset that was burned
	Status        string    `json:"status"`  // e.g., "SUCCESSFUL", "FAILED_TRANSACTION", "SKIPPED_ASSET_MISMATCH", "NO_TOKENS_TO_BURN"
	FailureReason string    `json:"failure_reason,omitempty"`
	Timestamp     time.Time `json:"timestamp"`
	Memo          string    `json:"memo,omitempty"`
}

// CalculationSkippedDetail holds information about an account skipped during reward calculation.
type CalculationSkippedDetail struct {
	AccountID       string `json:"account_id"`
	ProgramID       string `json:"program_id"`
	Reason          string `json:"reason"` // e.g., "EXCLUDED_BY_CONFIG", "BALANCE_PARSE_ERROR", "CALCULATED_REWARD_IS_ZERO_OR_NEGATIVE", "BELOW_MINIMUM_BALANCE"
	OriginalBalance string `json:"original_balance,omitempty"`
	Details         string `json:"details,omitempty"` // e.g., actual error message for parsing, or specific minimum not met
}

// FinalReport is the top-level struct containing all summary parts for a program execution.
type FinalReport struct {
	ProgramSummary          ProgramExecutionSummary    `json:"program_summary"`
	CalculationSkips        []CalculationSkippedDetail `json:"calculation_skips"`         // Participants skipped during calculation phase
	TransactionBatches      []TransactionBatchSummary  `json:"transaction_batches"`
	PreSubmissionFailures   []PaymentDetail            `json:"pre_submission_failures"`   // Payments that failed before being included in a batch by executor
	PostSubmissionFailures  []PaymentDetail            `json:"post_submission_failures"`  // Payments that were part of a batch that failed, or failed within a successful batch
}
