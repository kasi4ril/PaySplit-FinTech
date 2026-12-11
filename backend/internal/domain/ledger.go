package domain

type EntryDirection string

const (
	Debit  EntryDirection = "DEBIT"
	Credit EntryDirection = "CREDIT"
)

type LedgerLine struct {
	LedgerAccountID string
	Direction       EntryDirection
	AmountKobo      int64
}

type JournalEntry struct {
	Reference      string
	EntryType      string
	IdempotencyKey string
	Description    string
	Lines          []LedgerLine
}

// NewBalancedJournal validates that debits equal credits and all line amounts are strictly positive.
func NewBalancedJournal(ref, entryType, idempotencyKey, desc string, lines []LedgerLine) (JournalEntry, error) {
	if len(lines) < 2 {
		return JournalEntry{}, ErrUnbalancedJournal
	}

	var debitSum, creditSum int64
	for _, l := range lines {
		if l.AmountKobo <= 0 {
			return JournalEntry{}, ErrInvalidAmount
		}
		switch l.Direction {
		case Debit:
			debitSum += l.AmountKobo
		case Credit:
			creditSum += l.AmountKobo
		default:
			return JournalEntry{}, ErrUnbalancedJournal
		}
	}

	if debitSum != creditSum {
		return JournalEntry{}, ErrUnbalancedJournal
	}

	return JournalEntry{
		Reference:      ref,
		EntryType:      entryType,
		IdempotencyKey: idempotencyKey,
		Description:    desc,
		Lines:          lines,
	}, nil
}