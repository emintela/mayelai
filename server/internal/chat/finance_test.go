package chat

import (
	"strings"
	"testing"

	"mayelai/server/internal/config"
)

func TestFinancePrompt(t *testing.T) {
	s := testService()
	plain := s.buildPrompt(&testConv, nil, "hi", nil, "")
	if strings.Contains(plain[0].Content, "My Finances") {
		t.Fatal("normal chat got the finance instructions")
	}
	fin := s.buildPrompt(&testConv, nil, "where did I spend most?", nil, "BANK ACCOUNTS: Chase Checking 12,436.20 USD")
	sys := fin[0].Content
	if !strings.HasPrefix(sys, s.cfg.SystemPrompt) {
		t.Fatal("finance data must come after the fixed prompt (prompt caching)")
	}
	if !strings.Contains(sys, "My Finances") || !strings.Contains(sys, "Chase Checking 12,436.20 USD") || !strings.Contains(sys, "Never invent") {
		t.Fatalf("finance prompt: %s", sys)
	}
	if fin[len(fin)-1].Content != "where did I spend most?" {
		t.Fatalf("user message: %+v", fin[len(fin)-1])
	}
}

func TestModelFor(t *testing.T) {
	s := &Service{cfg: config.Config{ChatModel: "gpt-5-nano", SearchModel: "gpt-5-search-api", ReasoningEffort: "minimal", MaxOutputTokens: 1200,
		FinanceModel: "gpt-5-mini", FinanceReasoningEffort: "low", FinanceMaxOutputTokens: 6000}}
	for mode, want := range map[string][3]any{
		ModeChat:    {"gpt-5-nano", "minimal", 1200},
		ModeSearch:  {"gpt-5-search-api", "minimal", 1200},
		ModeFinance: {"gpt-5-mini", "low", 6000},
	} {
		m, e, n := s.modelFor(mode)
		if m != want[0] || e != want[1] || n != want[2] {
			t.Fatalf("%s: %s %s %d", mode, m, e, n)
		}
	}
	// No finance model set: same model as chat, still with room for the plan.
	s.cfg.FinanceModel = ""
	if m, e, n := s.modelFor(ModeFinance); m != "gpt-5-nano" || e != "minimal" || n != 6000 {
		t.Fatalf("fallback: %s %s %d", m, e, n)
	}
}
