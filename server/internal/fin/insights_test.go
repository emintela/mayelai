package fin

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestRemitter(t *testing.T) {
	for text, want := range map[string]string{
		"REMITLY* PAYMENT 123": "Remitly", "Wise Inc": "Wise", "TRANSFERWISE LTD": "Wise", "WU WESTERN UNION 8823": "Western Union",
		"M-PESA TOPUP": "M-Pesa", "Sendwave": "Sendwave", "Wisely Bank": "", "Otherwise Coffee": "", "Uber": "", "TAPTAP SEND": "Taptap Send",
	} {
		if got := remitter(text, ""); got != want {
			t.Fatalf("%q: %q, want %q", text, got, want)
		}
	}
}

func TestSentHomeAndSafeToSpend(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	today := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	if safe, err := s.SafeToSpend(ctx, "alice", today); err != nil || safe != nil {
		t.Fatalf("no bank: %+v %v", safe, err)
	}
	if err := s.Connect(ctx, "alice", "public-sandbox-x", "ins_1", "Bank"); err != nil {
		t.Fatal(err)
	}
	add := func(id, date, name, merchant string, cents int64, cat string) {
		t.Helper()
		_, err := s.pool.Exec(ctx, `INSERT INTO fin_transactions (plaid_transaction_id, item_id, user_id, plaid_account_id, date, name, merchant_name, amount_cents, currency, category)
			SELECT $1, id, 'alice', 'chk', $2::date, $3, $4, $5, 'USD', $6 FROM fin_items WHERE user_id = 'alice'`, id, date, name, merchant, cents, cat)
		if err != nil {
			t.Fatal(err)
		}
	}
	add("r1", "2026-11-04", "REMITLY* 4411", "Remitly", 20000, "TRANSFER_OUT")
	add("r2", "2026-10-15", "WESTERN UNION 8823", "", 15000, "TRANSFER_OUT")
	add("r3", "2026-11-02", "Wisely Bank fee", "", 5000, "TRANSFER_OUT")       // not a remittance
	add("r4", "2026-11-03", "Remitly refund", "Remitly", -3000, "TRANSFER_IN") // money in
	add("r5", "2026-04-20", "Remitly", "Remitly", 9900, "TRANSFER_OUT")        // older than 6 months
	add("n1", "2026-09-12", "Netflix", "Netflix", 1599, "ENTERTAINMENT")
	add("n2", "2026-10-12", "Netflix", "Netflix", 1599, "ENTERTAINMENT")

	sh, err := s.SentHome(ctx, "alice", today)
	if err != nil {
		t.Fatal(err)
	}
	if sh.MonthCents != 20000 || sh.LastMonthCents != 15000 || sh.SixMonthsCents != 35000 || len(sh.Months) != 6 ||
		sh.Months[0].Month != "2026-06" || sh.Months[5].Cents != 20000 || len(sh.ByService) != 2 || sh.ByService[0].Category != "Remitly" ||
		len(sh.Recent) != 2 || sh.Recent[0].Service != "Remitly" {
		t.Fatalf("sent home: %+v", sh)
	}

	// Cash: checking available 1,100 + savings 5,000. Netflix (15.99) is still due this month.
	// Budgets: food 300 with 80 spent keeps 220; entertainment 50 keeps 50 − 15.99 for Netflix.
	if err := s.SetBudget(ctx, "alice", "FOOD_AND_DRINK", 30000); err != nil {
		t.Fatal(err)
	}
	if err := s.SetBudget(ctx, "alice", "ENTERTAINMENT", 5000); err != nil {
		t.Fatal(err)
	}
	safe, err := s.SafeToSpend(ctx, "alice", today)
	if err != nil {
		t.Fatal(err)
	}
	if safe.CashCents != 610000 || safe.BillsCents != 1599 || len(safe.Bills) != 1 || safe.BudgetsCents != 25401 ||
		safe.SafeCents != 583000 || safe.DaysLeft != 21 || safe.PerDayCents != 27761 || safe.Until != "2026-11-30" {
		t.Fatalf("safe: %+v", safe)
	}
	// An overall budget (1,000, with 105.10 spent) replaces the category ones.
	if err := s.SetBudget(ctx, "alice", "TOTAL", 100000); err != nil {
		t.Fatal(err)
	}
	if safe, _ = s.SafeToSpend(ctx, "alice", today); safe.BudgetsCents != 100000-10510-1599 || safe.SafeCents != 610000-1599-(100000-10510-1599) {
		t.Fatalf("safe with total: %+v", safe)
	}
	// Netflix paid this month: no longer expected.
	add("n3", "2026-11-09", "Netflix", "Netflix", 1599, "ENTERTAINMENT")
	if safe, _ = s.SafeToSpend(ctx, "alice", today); safe.BillsCents != 0 {
		t.Fatalf("paid bill still counted: %+v", safe)
	}

	o, err := s.Overview(ctx, "alice", today)
	if err != nil || o.Safe == nil || o.Safe.CashCents != 610000 {
		t.Fatalf("overview safe: %+v %v", o.Safe, err)
	}
	sum, err := s.Summary(ctx, "alice", today)
	if err != nil || !strings.Contains(sum, "SAFE TO SPEND until 2026-11-30") || !strings.Contains(sum, "MONEY SENT HOME") || !strings.Contains(sum, "Remitly 200.00 USD") {
		t.Fatalf("summary: %v\n%s", err, sum)
	}
}
