package money

// Round reminders for likelemba groups: the day before and the day a round is
// due, members with the app who haven't paid yet are reminded, and the round's
// recipient is told it's their turn. When a round is late, unpaid members are
// reminded the day after and a week after, and the organizer gets one summary
// of who hasn't paid. Each reminder is recorded so it goes out once, however
// often the job runs. Rounds more than two weeks late are left alone.

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type RoundReminder struct {
	UserID        string
	Kind          string // pay_tomorrow, pay_today, receive_tomorrow, receive_today, pay_late, pay_late_week, organizer_late
	GroupID       uuid.UUID
	GroupName     string
	Round         int
	AmountCents   int64 // what each member pays
	PotCents      int64 // what the recipient receives
	Currency      string
	RecipientName string
	DueDate       time.Time
	Unpaid        []string // organizer_late: who hasn't paid
}

const lateWindowDays = 14

// DueReminders finds the reminders to send for rounds due today or tomorrow
// (calendar dates, UTC) and records them as sent.
func (s *Store) DueReminders(ctx context.Context, now time.Time) ([]RoundReminder, error) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	tomorrow := today.AddDate(0, 0, 1)
	rows, err := s.pool.Query(ctx, `
		SELECT g.id, g.name, g.currency, g.amount_cents, g.frequency, g.start_date,
			(SELECT count(*) FROM money_group_members m WHERE m.group_id = g.id), g.owner_id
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
		when           string // tomorrow, today, late, late_week
		date           time.Time
		owner          string
	}
	var dues []due
	for rows.Next() {
		var id uuid.UUID
		var name, currency, freq string
		var amount int64
		var start time.Time
		var n int
		var owner string
		if err := rows.Scan(&id, &name, &currency, &amount, &freq, &start, &n, &owner); err != nil {
			rows.Close()
			return nil, err
		}
		start = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
		for k := 1; k <= n; k++ {
			d := RoundDate(start, freq, k)
			late := int(today.Sub(d).Hours() / 24)
			when := ""
			switch {
			case d.Equal(today):
				when = "today"
			case d.Equal(tomorrow):
				when = "tomorrow"
			case late >= 7 && late <= lateWindowDays:
				when = "late_week"
			case late >= 1 && late <= lateWindowDays:
				when = "late"
			}
			if when != "" {
				dues = append(dues, due{id, name, currency, amount, amount * int64(n), k, when, d, owner})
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
		late := d.when == "late" || d.when == "late_week"
		if late {
			// One summary per round for the organizer: who hasn't paid yet.
			var unpaid []string
			for _, m := range members {
				if m.position != d.round && !m.paid {
					unpaid = append(unpaid, m.name)
				}
			}
			if len(unpaid) > 0 {
				tag, err := s.pool.Exec(ctx, `INSERT INTO onsave_late_summaries (group_id, round) VALUES ($1, $2) ON CONFLICT DO NOTHING`, d.id, d.round)
				if err != nil {
					return nil, err
				}
				if tag.RowsAffected() == 1 {
					out = append(out, RoundReminder{UserID: d.owner, Kind: "organizer_late", GroupID: d.id, GroupName: d.name, Round: d.round,
						AmountCents: d.amount, PotCents: d.pot, Currency: d.currency, RecipientName: recipient, DueDate: d.date, Unpaid: unpaid})
				}
			}
		}
		for _, m := range members {
			if m.user == "" {
				continue
			}
			kind := "pay_" + d.when
			if m.position == d.round {
				if late {
					continue
				}
				kind = "receive_" + d.when
			} else if m.paid {
				continue
			}
			if late && m.user == d.owner {
				continue // the organizer gets the summary instead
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
				AmountCents: d.amount, PotCents: d.pot, Currency: d.currency, RecipientName: recipient, DueDate: d.date})
		}
	}
	return out, nil
}
