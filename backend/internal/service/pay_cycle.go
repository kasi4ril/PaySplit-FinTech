package service

import (
	"time"
	_ "time/tzdata" // embed tzdata so Africa/Lagos resolves in minimal containers
)

// payrollLocation is the timezone pay cycles and salary reminders are computed
// in. PaySplit launches in Nigeria; keeping this in one place makes adding
// regions a one-line change.
var payrollLocation = func() *time.Location {
	if loc, err := time.LoadLocation("Africa/Lagos"); err == nil {
		return loc
	}
	return time.FixedZone("WAT", 60*60)
}()

// PayCycleStart returns the first instant of the calendar month containing t, in
// payroll time. A pay cycle is monthly and its start date is the idempotency key
// that prevents the same month being split twice.
func PayCycleStart(t time.Time) time.Time {
	lt := t.In(payrollLocation)
	return time.Date(lt.Year(), lt.Month(), 1, 0, 0, 0, 0, payrollLocation)
}

// NextSalaryDate returns the next occurrence of the user's expected salary day,
// clamping to the end of shorter months (e.g. day 31 in February).
func NextSalaryDate(now time.Time, day int) time.Time {
	lt := now.In(payrollLocation)
	today := time.Date(lt.Year(), lt.Month(), lt.Day(), 0, 0, 0, 0, payrollLocation)

	candidate := salaryDateInMonth(today.Year(), today.Month(), day)
	if candidate.Before(today) {
		year, month := today.Year(), today.Month()+1
		if month > time.December {
			year++
			month = time.January
		}
		candidate = salaryDateInMonth(year, month, day)
	}
	return candidate
}

// DaysUntil counts whole calendar days from now to target in payroll time.
func DaysUntil(now, target time.Time) int {
	n := now.In(payrollLocation)
	t := target.In(payrollLocation)
	start := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, payrollLocation)
	end := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, payrollLocation)
	return int(end.Sub(start).Hours() / 24)
}

func salaryDateInMonth(year int, month time.Month, day int) time.Time {
	if day < 1 {
		day = 1
	}
	lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, payrollLocation).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(year, month, day, 0, 0, 0, 0, payrollLocation)
}
