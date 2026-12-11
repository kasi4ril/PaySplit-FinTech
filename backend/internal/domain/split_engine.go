package domain

import (
	"fmt"
	"sort"
)

// ValidateRule checks domain invariants before persisting a split rule.
func ValidateRule(rule SplitRule) error {
	if rule.Priority < 1 || rule.Priority > 10 {
		return ErrInvalidPriority
	}
	if rule.AllocationValue <= 0 {
		return ErrInvalidAmount
	}
	if rule.AllocationType == AllocationPercentage && rule.AllocationValue > 10000 {
		return ErrInvalidPercentage
	}
	return nil
}

// EvaluateSplit deterministically computes allocations for a pay cycle.
// - originalSalaryKobo: the confirmed salary deposit amount (base for percentage rules).
// - availableKobo: actual spendable funds currently in the salary collection account.
func EvaluateSplit(originalSalaryKobo, availableKobo int64, rules []SplitRule) (SplitPlan, error) {
	if originalSalaryKobo <= 0 || availableKobo < 0 {
		return SplitPlan{}, ErrInvalidAmount
	}

	// 1. Filter ACTIVE rules and enforce max-1-rule-per-destination invariant.
	seenDestinations := make(map[string]bool)
	activeRules := make([]SplitRule, 0, len(rules))

	for _, r := range rules {
		destKey := fmt.Sprintf("%s:%s", r.DestinationType, r.DestinationID)
		if seenDestinations[destKey] {
			return SplitPlan{}, ErrDuplicateDestination
		}
		seenDestinations[destKey] = true

		if r.Status == RuleActive {
			if err := ValidateRule(r); err != nil {
				return SplitPlan{}, err
			}
			activeRules = append(activeRules, r)
		}
	}

	// 2. Sort deterministically: Priority ASC (1 highest), then CreatedAt ASC (tie-breaker).
	sort.SliceStable(activeRules, func(i, j int) bool {
		if activeRules[i].Priority != activeRules[j].Priority {
			return activeRules[i].Priority < activeRules[j].Priority
		}
		return activeRules[i].CreatedAt.Before(activeRules[j].CreatedAt)
	})

	remaining := availableKobo
	var totalAllocated int64
	items := make([]PlannedAllocation, 0, len(activeRules))

	succeededCount := 0
	skippedCount := 0

	// 3. Evaluate each rule all-or-nothing against remaining available funds.
	for _, r := range activeRules {
		var requested int64
		switch r.AllocationType {
		case AllocationFixed:
			requested = r.AllocationValue
		case AllocationPercentage:
			// Floor division guarantees cumulative percentages never exceed originalSalaryKobo.
			requested = (originalSalaryKobo * r.AllocationValue) / 10000
		}

		if requested <= 0 || requested > remaining {
			skippedCount++
			items = append(items, PlannedAllocation{
				RuleID:          r.ID,
				RuleName:        r.Name,
				DestinationType: r.DestinationType,
				DestinationID:   r.DestinationID,
				Priority:        r.Priority,
				RequestedKobo:   requested,
				AllocatedKobo:   0,
				Status:          ItemSkippedInsufficientFund,
				SkipReason:      fmt.Sprintf("requested %d kobo exceeds available %d kobo", requested, remaining),
			})
			continue
		}

		remaining -= requested
		totalAllocated += requested
		succeededCount++

		items = append(items, PlannedAllocation{
			RuleID:          r.ID,
			RuleName:        r.Name,
			DestinationType: r.DestinationType,
			DestinationID:   r.DestinationID,
			Priority:        r.Priority,
			RequestedKobo:   requested,
			AllocatedKobo:   requested,
			Status:          ItemPending, // Ready to be committed to ledger / payout queue
		})
	}

	overall := ExecSuccess
	if succeededCount == 0 && skippedCount > 0 {
		overall = ExecFailed
	} else if succeededCount > 0 && skippedCount > 0 {
		overall = ExecPartiallyCompleted
	}

	return SplitPlan{
		SourceSalaryKobo: originalSalaryKobo,
		TotalAllocated:   totalAllocated,
		RemainingKobo:    remaining,
		OverallStatus:    overall,
		Items:            items,
	}, nil
}
