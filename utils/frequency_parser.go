package utils

import (
	"fmt"
	// "strconv" // No longer needed
	"strings"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/shopspring/decimal" // Import decimal package
)

// CalculatePayoutsPerDay estimates the number of times a cron-like frequency will trigger in a 24-hour period.
// It handles "@every XhYmZs" and standard cron expressions.
func CalculatePayoutsPerDay(frequency string) (int, error) {
	if strings.HasPrefix(frequency, "@every") {
		durationStr := strings.TrimPrefix(frequency, "@every ")
		duration, err := time.ParseDuration(durationStr)
		if err != nil {
			return 0, fmt.Errorf("invalid @every format '%s': %w", frequency, err)
		}
		if duration <= 0 {
			return 0, fmt.Errorf("duration for @every must be positive: %s", frequency)
		}
		payouts := int(24 * time.Hour / duration)
		if payouts == 0 { // If duration is > 24h, it's 0 payouts per day for this logic.
			return 0, nil // Or handle as 1 if it means "once within the next 24h if it falls today"
		}
		return payouts, nil
	}

	// For standard cron expressions, it's more complex to get an exact count per day
	// as it depends on the specific day. We'll estimate based on common patterns.
	// This is a simplification. A more robust cron parser might be needed for perfect accuracy
	// across all complex cron expressions (e.g., considering specific days of the week/month).
	schedule, err := cron.ParseStandard(frequency)
	if err != nil {
		return 0, fmt.Errorf("invalid standard cron format '%s': %w", frequency, err)
	}

	// Estimate by checking occurrences over a sample 24-hour period.
	// This is an approximation and might not be perfect for all cron edge cases.
	now := time.Now()
	count := 0
	next := schedule.Next(now)
	dayAfterTomorrow := now.Add(48 * time.Hour) // Check over a 2-day window then average for stability

	// Count occurrences in the next 24 hours from the first 'next' time
	firstNext := next
	limit := firstNext.Add(24 * time.Hour)

	for next.Before(limit) && next.Before(dayAfterTomorrow) { // Ensure we don't run too long
		// Check if 'next' is within the 24-hour window from the *first* occurrence
		// This handles cases where the cron might trigger just after 'now' but then many times in the next 24h
		if !next.After(limit) {
			count++
		}
		// Get the next occurrence from the current 'next'
		currentNext := next
		next = schedule.Next(currentNext)
		// Break if next schedule is same as current, indicating no further valid times or an issue
		if next.Equal(currentNext) {
			break
		}
	}
	
	// If the first 'next' is already beyond 24 hours from 'now', it means it won't run today.
	if firstNext.After(now.Add(24 * time.Hour)) && count == 0 {
	    return 0, nil
    }
    // If count is 0 but firstNext was within 24h, it means it runs once.
    if count == 0 && !firstNext.After(now.Add(24*time.Hour)) {
        return 1, nil
    }

	return count, nil
}

// Helper to parse percentage string (e.g., "70%") to a decimal
func ParsePercentage(percentStr string) (decimal.Decimal, error) {
	trimmed := strings.TrimSpace(percentStr)
	trimmed = strings.TrimSuffix(trimmed, "%")
	val, err := decimal.NewFromString(trimmed)
	if err != nil {
		return decimal.Zero, fmt.Errorf("invalid percentage string '%s': %w", percentStr, err)
	}
	if val.LessThan(decimal.Zero) || val.GreaterThan(decimal.NewFromInt(100)) {
		return decimal.Zero, fmt.Errorf("percentage '%s' must be between 0 and 100", percentStr)
	}
	return val.Div(decimal.NewFromInt(100)), nil // Convert to fraction, e.g., 70% -> 0.70
}
