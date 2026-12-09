package money

// Round reminders for likelemba groups: the day before and the day a round is
// due, members with the app who haven't paid yet are reminded, and the round's
// recipient is told it's their turn. Each reminder is recorded so it goes out
// once, however often the job runs.

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type RoundReminder struct {
	UserID        string
	Kind          string // pay_tomorrow, pay_today, receive_tomorrow, receive_today
	GroupID       uuid.UUID
	GroupName     string
	Round         int
	AmountCents   int64 // what each member pays
	PotCents      int64 // what the recipient receives
	Currency      string
	RecipientName string
}

// DueReminders finds the reminders to send for rounds due today or tomorrow
// (calendar dates, UTC) and records them as sent.
func (s *Store) DueReminders(ctx context.Context, now time.Time) ([]RoundReminder, error) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	tomorrow := today.AddDate(0, 0, 1)
	rows, err := s.pool.Query(ctx, `
		SELECT g.id, g.name, g.currency, g.amount_cents, g.frequency, g.start_date,
			(SELECT count(*) FROM money_group_members m WHERE m.group_id = g.id)
		FROM money_groups g
		WHERE g.status = 'active' AND g.start_date IS NOT NULL AND g.start_date <= $1
		ORDER BY g.id LIMIT 5000`, tomorrow)
	if err != nil {
		return nil, err
	}
	type due struct {
		id             uuid.UUID
		name, currency string
		amount, pot    int64
		round          int
		when           string
	}
	var dues []due
	for rows.Next() {
		var id uuid.UUID
		var name, currency, freq string
		var amount int64
		var start time.Time
		var n int
		if err := rows.Scan(&id, &name, &currency, &amount, &freq, &start, &n); err != nil {
			rows.Close()
			return nil, err
		}
		start = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
		for k := 1; k <= n; k++ {
			d := RoundDate(start, freq, k)
			switch {
			case d.Equal(today):
				dues = append(dues, due{id, name, currency, amount, amount * int64(n), k, "today"})
			case d.Equal(tomorrow):
				dues = append(dues, due{id, name, currency, amount, amount * int64(n), k, "tomorrow"})
			}
			if d.After(tomorrow) {
				break
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := []RoundReminder{}
	for _, d := range dues {
		var paidOut bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM money_group_payouts WHERE group_id = $1 AND round = $2)`, d.id, d.round).Scan(&paidOut); err != nil {
			return nil, err
		}
		if paidOut {
			continue
		}
		mrows, err := s.pool.Query(ctx, `
			SELECT m.id, m.name, COALESCE(m.user_id, ''), m.position, p.status IS NOT NULL
			FROM money_group_members m
			LEFT JOIN money_group_payments p ON p.member_id = m.id AND p.round = $2
			WHERE m.group_id = $1 ORDER BY m.position`, d.id, d.round)
		if err != nil {
			return nil, err
		}
		type member struct {
			id         uuid.UUID
			name, user string
			position   int
			paid       bool
		}
		var members []member
		recipient := ""
		for mrows.Next() {
			var m member
			if err := mrows.Scan(&m.id, &m.name, &m.user, &m.position, &m.paid); err != nil {
				mrows.Close()
				return nil, err
			}
			if m.position == d.round {
				recipient = m.name
			}
			members = append(members, m)
		}
		mrows.Close()
		if err := mrows.Err(); err != nil {
			return nil, err
		}
		for _, m := range members {
			if m.user == "" {
				continue
			}
			kind := "pay_" + d.when
			if m.position == d.round {
				kind = "receive_" + d.when
			} else if m.paid {
				continue
			}
			tag, err := s.pool.Exec(ctx, `INSERT INTO onsave_round_reminders (group_id, round, member_id, kind) VALUES ($1, $2, $3, $4)
				ON CONFLICT DO NOTHING`, d.id, d.round, m.id, kind)
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() == 0 {
				continue
			}
			out = append(out, RoundReminder{UserID: m.user, Kind: kind, GroupID: d.id, GroupName: d.name, Round: d.round,
				AmountCents: d.amount, PotCents: d.pot, Currency: d.currency, RecipientName: recipient})
		}
	}
	return out, nil
}
