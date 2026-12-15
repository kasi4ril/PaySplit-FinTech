package postgres

import (
	"context"
	"time"
)

// ListUsersForSalaryReminders returns active, verified customers whose KYC is
// approved and who have told us when they expect their salary.
func (r *AuthRepository) ListUsersForSalaryReminders(ctx context.Context) ([]UserRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.id, u.email, u.role, u.status, u.first_name, u.last_name,
		       u.expected_salary_day, u.created_at
		FROM users u
		JOIN kyc_records k ON k.user_id = u.id AND k.status = 'APPROVED'
		WHERE u.role = 'CUSTOMER'
		  AND u.status = 'ACTIVE'
		  AND u.email_verified_at IS NOT NULL
		  AND u.expected_salary_day IS NOT NULL
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []UserRecord
	for rows.Next() {
		var u UserRecord
		if err := rows.Scan(
			&u.ID, &u.Email, &u.Role, &u.Status, &u.FirstName, &u.LastName,
			&u.ExpectedSalaryDay, &u.CreatedAt,
		); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// HasAuditActionSince reports whether an action was already recorded for a user
// since the given time. It is used to keep reminders to one per day even when
// the process restarts.
func (r *AuthRepository) HasAuditActionSince(ctx context.Context, userID, action string, since time.Time) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM audit_logs
			WHERE actor_id = $1 AND action = $2 AND created_at > $3
		)
	`, userID, action, since).Scan(&exists)
	return exists, err
}
