package domain

import (
	"errors"
	"time"
)

// Domain errors used across the application and mapped to HTTP status codes in transport.
var (
	ErrInvalidAmount         = errors.New("amount must be greater than zero")
	ErrUnbalancedJournal     = errors.New("journal entry debits must equal credits")
	ErrDuplicateDestination  = errors.New("destination already has an assigned split rule")
	ErrInvalidPercentage     = errors.New("percentage basis points must be between 1 and 10000")
	ErrInvalidPriority       = errors.New("priority must be between 1 and 10")
	ErrInsufficientFunds     = errors.New("insufficient available funds")
)

type DestinationType string

const (
	DestinationWallet      DestinationType = "WALLET"
	DestinationBeneficiary DestinationType = "BENEFICIARY"
)

type AllocationType string

const (
	AllocationFixed      AllocationType = "FIXED"
	AllocationPercentage AllocationType = "PERCENTAGE"
)

type RuleStatus string

const (
	RuleDraft  RuleStatus = "DRAFT"
	RuleActive RuleStatus = "ACTIVE"
	RulePaused RuleStatus = "PAUSED"
)

type ExecutionItemStatus string

const (
	ItemPending                 ExecutionItemStatus = "PENDING"
	ItemSuccess                 ExecutionItemStatus = "SUCCESS"
	ItemSkippedInsufficientFund ExecutionItemStatus = "SKIPPED_INSUFFICIENT_FUNDS"
)

type ExecutionStatus string

const (
	ExecPending            ExecutionStatus = "PENDING"
	ExecSuccess            ExecutionStatus = "SUCCESS"
	ExecPartiallyCompleted ExecutionStatus = "PARTIALLY_COMPLETED"
	ExecFailed             ExecutionStatus = "FAILED"
)

// SplitRule represents a user's configured instruction for a single destination.
type SplitRule struct {
	ID              string
	UserID          string
	Name            string
	DestinationType DestinationType
	DestinationID   string // WalletID or BeneficiaryID
	AllocationType  AllocationType
	// AllocationValue is kobo for FIXED, or basis points (1..10000) for PERCENTAGE.
	AllocationValue int64
	Priority        int // 1 (highest) to 10 (lowest)
	Status          RuleStatus
	CreatedAt       time.Time
}

// PlannedAllocation is the deterministic outcome of evaluating one SplitRule.
type PlannedAllocation struct {
	RuleID          string
	RuleName        string
	DestinationType DestinationType
	DestinationID   string
	Priority        int
	RequestedKobo   int64
	AllocatedKobo   int64
	Status          ExecutionItemStatus
	SkipReason      string
}

// SplitPlan is the complete deterministic calculation for a salary pay cycle.
type SplitPlan struct {
	SourceSalaryKobo int64
	TotalAllocated   int64
	RemainingKobo    int64
	OverallStatus    ExecutionStatus
	Items            []PlannedAllocation
}