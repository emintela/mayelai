package fin

import (
	"context"
	"testing"
	"time"
)

func TestPeriodsAndIncome(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	today := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)

	if p, err := s.Periods(ctx, "alice", today); err != nil || p.Connected || len(p.Periods) != 3 || p.Periods[2].SpentCents != 0 {
		t.Fatalf("empty periods: %+v %v", p, err)
	}
	if v, err := s.Income(ctx, "alice", today); err != nil || v.Connected || v.MonthlyCents != 0 || len(v.Months) != 6 {
		t.Fatalf("empty income: %+v %v", v, err)
	}

	if err := s.Connect(ctx, "alice", "public-sandbox-x", "ins_1", "Bank"); err != nil {
		t.Fatal(err)
	}
	add := func(id, date, name, merchant string, cents int64, cat, detail string) {
		_, err := s.pool.Exec(ctx, `INSERT INTO fin_transactions (plaid_transaction_id, item_id, user_id, plaid_account_id, date, name, merchant_name, amount_cents, category, category_detail)
			SELECT $1, id, 'alice', 'chk', $2::date, $3, $4, $5, $6, $7 FROM fin_items LIMIT 1`, id, date, name, merchant, cents, cat, detail)
		if err != nil {
			t.Fatal(err)
		}
	}
	add("m1", "2026-03-05", "Market", "Market", 10000, "FOOD_AND_DRINK", "")
	add("x1", "2026-11-11", "Tomorrow", "", 5000, "FOOD_AND_DRINK", "") // after today: left out
	add("p1", "2026-09-01", "ACME CORP PAYROLL PPD ID: 123", "", -400000, "INCOME", "INCOME_WAGES")
	add("p2", "2026-10-01", "ACME CORP PAYROLL PPD ID: 456", "", -400000, "INCOME", "INCOME_WAGES")
	add("u1", "2026-10-15", "UBER DRIVER 8812", "Uber Driver", -70000, "INCOME", "INCOME_OTHER_INCOME")
	add("old", "2026-07-01", "ACME CORP PAYROLL", "", -400000, "INCOME", "INCOME_WAGES") // older than 3 months

	p, err := s.Periods(ctx, "alice", today)
	if err != nil {
		t.Fatal(err)
	}
	month, quarter, year := p.Periods[0], p.Periods[1], p.Periods[2]
	if month.Key != "month" || month.Start != "2026-11-01" || quarter.Start != "2026-10-01" || year.Start != "2026-01-01" || year.End != "2026-11-10" {
		t.Fatalf("ranges: %+v", p.Periods)
	}
	// October has $40 + $999 of spending; March adds $100 to the year only.
	if quarter.SpentCents != month.SpentCents+103900 || year.SpentCents != quarter.SpentCents+10000 {
		t.Fatalf("totals: month %d quarter %d year %d", month.SpentCents, quarter.SpentCents, year.SpentCents)
	}
	if year.DataFrom != "2026-03-05" || quarter.DataFrom != "" {
		t.Fatalf("data from: year %q quarter %q", year.DataFrom, quarter.DataFrom)
	}

	if err := s.SetIncomeGoal(ctx, "alice", 150000); err != nil {
		t.Fatal(err)
	}
	if err := s.SetIncomeGoal(ctx, "alice", -1); err == nil {
		t.Fatal("negative goal accepted")
	}
	v, err := s.Income(ctx, "alice", today)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Sources) != 3 || v.Sources[0].Name != "ACME CORP" || v.Sources[0].Kind != "INCOME_WAGES" || v.Sources[0].MonthlyCents != 266666 ||
		v.Sources[0].Count != 2 || v.Sources[1].Name != "Payroll" || v.Sources[2].Name != "Uber Driver" || v.Sources[2].MonthlyCents != 23333 {
		t.Fatalf("sources: %+v", v.Sources)
	}
	if v.MonthlyCents != (800000+250000+70000)/3 || v.GoalCents != 150000 {
		t.Fatalf("income: %d goal %d", v.MonthlyCents, v.GoalCents)
	}
	if v.Months[0].Month != "2026-06" || v.Months[1].Cents != 400000 || v.Months[4].Cents != 470000 || v.Months[5].Cents != 250000 {
		t.Fatalf("months: %+v", v.Months)
	}
	if err := s.SetIncomeGoal(ctx, "alice", 0); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Income(ctx, "alice", today); v.GoalCents != 0 {
		t.Fatalf("goal not cleared: %d", v.GoalCents)
	}
}

func TestPayerName(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"", "ACME CORP PAYROLL PPD ID: 123"}: "ACME CORP",
		{"", "GUSTO DIR DEP 0915"}:            "GUSTO",
		{"Uber", "UBER 8812"}:                 "Uber",
		{"", "Payroll"}:                       "Payroll",
	} {
		if got := payerName(in[0], in[1]); got != want {
			t.Errorf("payerName(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
}
