package fin

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Period is what was spent from Start through today (this month, quarter or year).
type Period struct {
	Key        string          `json:"key"` // month | quarter | year
	Start      string          `json:"start"`
	End        string          `json:"end"`
	SpentCents int64           `json:"spent_cents"`
	ByCategory []CategorySpend `json:"by_category"`
	// DataFrom is set when the bank history starts after Start, so the
	// total covers less than the whole period.
	DataFrom string `json:"data_from,omitempty"`
}

type Periods struct {
	Currency  string   `json:"currency"`
	Connected bool     `json:"connected"`
	Periods   []Period `json:"periods"`
}

func quarterStart(d time.Time) time.Time {
	m := time.Month((int(d.Month())-1)/3*3 + 1)
	return time.Date(d.Year(), m, 1, 0, 0, 0, 0, time.UTC)
}

// Periods returns spending for this month, this quarter and this year, by category.
func (s *Service) Periods(ctx context.Context, user string, today time.Time) (*Periods, error) {
	cur, connected, err := s.mainCurrency(ctx, user)
	if err != nil {
		return nil, err
	}
	day := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	starts := []struct {
		key string
		at  time.Time
	}{
		{"month", time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)},
		{"quarter", quarterStart(day)},
		{"year", time.Date(day.Year(), 1, 1, 0, 0, 0, 0, time.UTC)},
	}
	out := &Periods{Currency: cur, Connected: connected, Periods: []Period{}}
	var first *time.Time
	if err := s.pool.QueryRow(ctx, `SELECT min(date) FROM fin_transactions WHERE user_id = $1 AND currency = $2`, user, cur).Scan(&first); err != nil {
		return nil, err
	}
	for _, p := range starts {
		cats, total, err := s.spending(ctx, user, cur, p.at, day.AddDate(0, 0, 1))
		if err != nil {
			return nil, err
		}
		v := Period{Key: p.key, Start: p.at.Format("2006-01-02"), End: day.Format("2006-01-02"), SpentCents: total, ByCategory: cats}
		if first != nil && first.After(p.at) {
			v.DataFrom = first.Format("2006-01-02")
		}
		out.Periods = append(out.Periods, v)
	}
	return out, nil
}

// ---------- income ----------

// IncomeSource is one payer (an employer, a client, a benefit), averaged per month.
type IncomeSource struct {
	Name         string `json:"name"`
	Kind         string `json:"kind"` // Plaid detail, e.g. INCOME_WAGES
	MonthlyCents int64  `json:"monthly_cents"`
	Count        int    `json:"count"`
	Last         string `json:"last"`
}

type Income struct {
	Currency     string         `json:"currency"`
	Connected    bool           `json:"connected"`
	MonthlyCents int64          `json:"monthly_cents"` // average over the last 3 months
	Sources      []IncomeSource `json:"sources"`       // biggest first; the first is the main income
	Months       []MonthTotal   `json:"months"`        // last 6 months, oldest first
	GoalCents    int64          `json:"goal_cents"`    // extra income they want per month (0 = none)
}

var payerNoise = regexp.MustCompile(`(?i)\b(ppd|ccd|web|id|des|indn|co|entry|descr|payroll|dir dep|direct dep(osit)?)\b.*$|[0-9#:*/-]+`)

// payerName turns "ACME CORP PAYROLL PPD ID: 123" into "ACME CORP".
func payerName(merchant, name string) string {
	if strings.TrimSpace(merchant) != "" {
		return clip(strings.TrimSpace(merchant), 40)
	}
	n := strings.Join(strings.Fields(payerNoise.ReplaceAllString(name, " ")), " ")
	if n == "" {
		n = strings.TrimSpace(name)
	}
	return clip(n, 40)
}

// Income finds money coming in (Plaid's INCOME category) over the last 3
// months, by payer, plus the last 6 months' totals and the person's goal.
func (s *Service) Income(ctx context.Context, user string, today time.Time) (*Income, error) {
	cur, connected, err := s.mainCurrency(ctx, user)
	if err != nil {
		return nil, err
	}
	out := &Income{Currency: cur, Connected: connected, Sources: []IncomeSource{}, Months: []MonthTotal{}}
	if err := s.pool.QueryRow(ctx, `SELECT coalesce((SELECT goal_cents FROM fin_income_goals WHERE user_id = $1), 0)`, user).Scan(&out.GoalCents); err != nil {
		return nil, err
	}
	day := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	from := day.AddDate(0, -3, 1)
	rows, err := s.pool.Query(ctx, `SELECT merchant_name, name, category_detail, -amount_cents, date FROM fin_transactions
		WHERE user_id = $1 AND currency = $2 AND category = 'INCOME' AND amount_cents < 0 AND date >= $3 AND date <= $4
		ORDER BY date`, user, cur, from, day)
	if err != nil {
		return nil, err
	}
	type acc struct {
		IncomeSource
		total int64
		kinds map[string]int
	}
	by := map[string]*acc{}
	var total int64
	for rows.Next() {
		var merchant, name, detail string
		var cents int64
		var date time.Time
		if err := rows.Scan(&merchant, &name, &detail, &cents, &date); err != nil {
			rows.Close()
			return nil, err
		}
		key := payerName(merchant, name)
		a := by[key]
		if a == nil {
			a = &acc{IncomeSource: IncomeSource{Name: key}, kinds: map[string]int{}}
			by[key] = a
		}
		a.total += cents
		a.Count++
		a.kinds[detail]++
		a.Last = date.Format("2006-01-02")
		total += cents
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, a := range by {
		best := 0
		for k, n := range a.kinds {
			if n > best || (n == best && k < a.Kind) {
				a.Kind, best = k, n
			}
		}
		a.MonthlyCents = a.total / 3
		out.Sources = append(out.Sources, a.IncomeSource)
	}
	sort.Slice(out.Sources, func(i, j int) bool {
		if out.Sources[i].MonthlyCents != out.Sources[j].MonthlyCents {
			return out.Sources[i].MonthlyCents > out.Sources[j].MonthlyCents
		}
		return out.Sources[i].Name < out.Sources[j].Name
	})
	out.MonthlyCents = total / 3

	start := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -5, 0)
	got := map[string]int64{}
	mrows, err := s.pool.Query(ctx, `SELECT to_char(date, 'YYYY-MM'), sum(-amount_cents)::bigint FROM fin_transactions
		WHERE user_id = $1 AND currency = $2 AND category = 'INCOME' AND amount_cents < 0 AND date >= $3 AND date <= $4
		GROUP BY 1`, user, cur, start, day)
	if err != nil {
		return nil, err
	}
	for mrows.Next() {
		var m string
		var c int64
		if err := mrows.Scan(&m, &c); err != nil {
			mrows.Close()
			return nil, err
		}
		got[m] = c
	}
	mrows.Close()
	if err := mrows.Err(); err != nil {
		return nil, err
	}
	for i := 0; i < 6; i++ {
		m := start.AddDate(0, i, 0).Format("2006-01")
		out.Months = append(out.Months, MonthTotal{Month: m, Cents: got[m]})
	}
	return out, nil
}

// SetIncomeGoal saves how much extra income the person wants per month (0 clears it).
func (s *Service) SetIncomeGoal(ctx context.Context, user string, cents int64) error {
	if cents < 0 || cents > 100_000_000 {
		return ErrInvalid
	}
	if cents == 0 {
		_, err := s.pool.Exec(ctx, `DELETE FROM fin_income_goals WHERE user_id = $1`, user)
		return err
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO fin_income_goals (user_id, goal_cents) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET goal_cents = EXCLUDED.goal_cents, updated_at = now()`, user, cents)
	return err
}
