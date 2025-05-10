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
}
