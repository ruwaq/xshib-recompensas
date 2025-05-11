package appcontext

import (
	"bufio"
	"os"
	"sync" // Added for sync.Mutex
	"time" // Added for time.Timer

	"github.com/munay/xshib-rewards-system/config"
	"github.com/munay/xshib-rewards-system/models"
	"github.com/munay/xshib-rewards-system/rewards"
	"github.com/munay/xshib-rewards-system/scheduler"
)

// AppContext holds shared application resources.
type AppContext struct {
	Reader         *bufio.Reader
	Config         *config.Config
	Calculator     *rewards.Calculator
	PayoutExecutor *rewards.PayoutExecutor
	Scheduler      *scheduler.Scheduler
	PayoutsCache       *models.PayoutsCache
	LogFile            *os.File
	ExecutionLock      sync.Mutex // Added for sequential program execution
	StandbyWakeupTimer *time.Timer // Timer to wake up scheduler from standby
	StandbyMutex       sync.Mutex  // Mutex to protect StandbyWakeupTimer

	// Accumulated summaries for consolidated reporting
	ProgramRunSummaries    []models.ProgramExecutionSummary `json:"-"` // Store summaries of each program run
	UnclaimedBurnSummaries []models.BurnOperationSummary    `json:"-"` // Store summaries of unclaimed token burns
	DailyBurnSummaries     []models.BurnOperationSummary    `json:"-"` // Store summaries of daily token burns
	SummariesMutex         sync.Mutex                       `json:"-"` // To protect access to the summary slices
}

// AddProgramRunSummary appends a program execution summary to the context.
func (ac *AppContext) AddProgramRunSummary(summary models.ProgramExecutionSummary) {
	ac.SummariesMutex.Lock()
	defer ac.SummariesMutex.Unlock()
	ac.ProgramRunSummaries = append(ac.ProgramRunSummaries, summary)
}

// AddUnclaimedBurnSummary appends an unclaimed token burn summary.
func (ac *AppContext) AddUnclaimedBurnSummary(summary models.BurnOperationSummary) {
	ac.SummariesMutex.Lock()
	defer ac.SummariesMutex.Unlock()
	// Only add if it's a meaningful burn (successful or attempted and failed)
	if summary.Status != "SKIPPED_ASSET_MISMATCH" && summary.Status != "NO_TOKENS_TO_BURN" && summary.Status != "" {
		ac.UnclaimedBurnSummaries = append(ac.UnclaimedBurnSummaries, summary)
	}
}

// AddDailyBurnSummary appends a daily token burn summary.
func (ac *AppContext) AddDailyBurnSummary(summary models.BurnOperationSummary) {
	ac.SummariesMutex.Lock()
	defer ac.SummariesMutex.Unlock()
	ac.DailyBurnSummaries = append(ac.DailyBurnSummaries, summary)
}

// ClearAccumulatedSummaries resets the stored summaries.
func (ac *AppContext) ClearAccumulatedSummaries() {
	ac.SummariesMutex.Lock()
	defer ac.SummariesMutex.Unlock()
	ac.ProgramRunSummaries = make([]models.ProgramExecutionSummary, 0)
	ac.UnclaimedBurnSummaries = make([]models.BurnOperationSummary, 0)
	ac.DailyBurnSummaries = make([]models.BurnOperationSummary, 0)
}

// GetConfig returns the application configuration.
func (ac *AppContext) GetConfig() *config.Config {
	return ac.Config
}

// GetPayoutExecutor returns the payout executor instance.
func (ac *AppContext) GetPayoutExecutor() *rewards.PayoutExecutor {
	return ac.PayoutExecutor
}

// GetPayoutsCache returns the payouts cache instance.
func (ac *AppContext) GetPayoutsCache() *models.PayoutsCache {
	return ac.PayoutsCache
}

// GetProgramRunSummaries returns the accumulated program run summaries.
func (ac *AppContext) GetProgramRunSummaries() []models.ProgramExecutionSummary {
	ac.SummariesMutex.Lock()
	defer ac.SummariesMutex.Unlock()
	// Return a copy to avoid race conditions if the caller modifies the slice
	summaries := make([]models.ProgramExecutionSummary, len(ac.ProgramRunSummaries))
	copy(summaries, ac.ProgramRunSummaries)
	return summaries
}

// GetUnclaimedBurnSummaries returns the accumulated unclaimed burn summaries.
func (ac *AppContext) GetUnclaimedBurnSummaries() []models.BurnOperationSummary {
	ac.SummariesMutex.Lock()
	defer ac.SummariesMutex.Unlock()
	summaries := make([]models.BurnOperationSummary, len(ac.UnclaimedBurnSummaries))
	copy(summaries, ac.UnclaimedBurnSummaries)
	return summaries
}

// GetDailyBurnSummaries returns the accumulated daily burn summaries.
func (ac *AppContext) GetDailyBurnSummaries() []models.BurnOperationSummary {
	ac.SummariesMutex.Lock()
	defer ac.SummariesMutex.Unlock()
	summaries := make([]models.BurnOperationSummary, len(ac.DailyBurnSummaries))
	copy(summaries, ac.DailyBurnSummaries)
	return summaries
}

// GetNetwork returns the network string from the config.
func (ac *AppContext) GetNetwork() string {
	if ac.Config != nil {
		return ac.Config.Network
	}
	return "" // Or a default/error value
}
