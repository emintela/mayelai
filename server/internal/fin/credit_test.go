package fin

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestCreditBuilder(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	today := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)

	v, err := s.Credit(ctx, "alice")
	if err != nil || v.HasBank || len(v.Done) != 0 || v.Utilization != nil {
		t.Fatalf("empty: %+v %v", v, err)
	}
	if err := s.SetCreditStep(ctx, "alice", "card", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCreditStep(ctx, "alice", "id", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCreditStep(ctx, "alice", "id", true); err != nil { // twice is fine
		t.Fatal(err)
	}
	if err := s.SetCreditStep(ctx, "alice", "nope", true); err == nil {
		t.Fatal("unknown step accepted")
	}
	for _, bad := range []struct {
		score int
		on    string
	}{{299, "2026-11-01"}, {851, "2026-11-01"}, {700, "2026-11-27"}, {700, "nov"}} {
		if _, err := s.AddCreditScore(ctx, "alice", bad.score, bad.on, today); err == nil {
			t.Fatalf("bad score accepted: %+v", bad)
		}
	}
	first, err := s.AddCreditScore(ctx, "alice", 640, "2026-09-01", today)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddCreditScore(ctx, "alice", 671, "2026-11-20", today); err != nil {
		t.Fatal(err)
	}
	if err := s.Connect(ctx, "alice", "public-sandbox-x", "ins_1", "Bank"); err != nil {
		t.Fatal(err)
	}
	v, err = s.Credit(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	// Steps come back in path order; the fake bank has checking and a $410.25 / $2,000 card.
	if len(v.Done) != 2 || v.Done[0] != "id" || v.Done[1] != "card" || !v.HasBank || len(v.Cards) != 1 {
		t.Fatalf("credit: %+v", v)
	}
	if v.Utilization == nil || *v.Utilization < 20.5 || *v.Utilization > 20.52 {
		t.Fatalf("utilization: %v", v.Utilization)
	}
	if len(v.Scores) != 2 || v.Scores[0].Score != 640 || v.Scores[1].On != "2026-11-20" {
		t.Fatalf("scores: %+v", v.Scores)
	}
	if err := s.SetCreditStep(ctx, "alice", "card", false); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCreditScore(ctx, "bob", first.ID); err != nil { // someone else's: no effect
		t.Fatal(err)
	}
	if err := s.DeleteCreditScore(ctx, "alice", first.ID); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Credit(ctx, "alice"); len(v.Done) != 1 || len(v.Scores) != 1 {
		t.Fatalf("after undo: %+v", v)
	}
}

func TestScamCheck(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	today := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	if v, err := s.ScamCheck(ctx, "alice", today); err != nil || v.Connected || len(v.Flags) != 0 {
		t.Fatalf("empty: %+v %v", v, err)
	}
	if err := s.Connect(ctx, "alice", "public-sandbox-x", "ins_1", "Bank"); err != nil {
		t.Fatal(err)
	}
	add := func(id, date, name, merchant string, cents int64) {
		_, err := s.pool.Exec(ctx, `INSERT INTO fin_transactions (plaid_transaction_id, item_id, user_id, plaid_account_id, date, name, merchant_name, amount_cents)
			SELECT $1, id, 'alice', 'chk', $2::date, $3, $4, $5 FROM fin_items LIMIT 1`, id, date, name, merchant, cents)
		if err != nil {
			t.Fatal(err)
		}
	}
	add("scam-c1", "2026-11-20", "COINBASE.COM 8881", "Coinbase", 150000)
	add("scam-c2", "2026-11-02", "BITCOIN DEPOT ATM", "", 80000)
	add("scam-c3", "2026-11-03", "Coinbase", "Coinbase", 1000)           // too small
	add("scam-c4", "2026-08-01", "Coinbase", "Coinbase", 900000)         // older than 60 days
	add("scam-c5", "2026-11-21", "Coinbase refund", "Coinbase", -150000) // money in
	add("scam-g1", "2026-11-18", "TARGET GIFT CARD", "", 50000)
	add("scam-w1", "2026-11-10", "OUTGOING WIRE TRANSFER", "", 300000)
	add("scam-w2", "2026-11-11", "WIRELESS BILL", "", 90000) // "wire" inside a word: not a wire
	add("scam-t1", "2026-11-05", "FX TRADING CLUB LTD", "", 60000)
	add("scam-n1", "2026-11-06", "Google Gemini", "Google", 2000)

	v, err := s.ScamCheck(ctx, "alice", today)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range v.Flags {
		got = append(got, f.Kind+":"+f.Date)
	}
	want := "crypto:2026-11-20,gift_card:2026-11-18,wire:2026-11-10,trading:2026-11-05,crypto:2026-11-02"
	if strings.Join(got, ",") != want {
		t.Fatalf("flags: %s", strings.Join(got, ","))
	}
	if v.Totals["crypto"] != 230000 || v.Totals["wire"] != 300000 {
		t.Fatalf("totals: %v", v.Totals)
	}
}
