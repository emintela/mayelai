package routes

import (
	"context"
	"sort"
	"testing"
	"time"

	"mayelai/server/internal/money"
)

func TestRoundReminders(t *testing.T) {
	app, _, store, _ := moneyAppWithPush(t, 0, 0)
	ms := money.NewStore(store.Pool())
	ctx := context.Background()
	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	at := time.Date(now.Year(), now.Month(), now.Day(), 14, 0, 0, 0, time.UTC)

	// Group 1 starts today: Eddy (alice) receives round 1; Bob has paid, Carol hasn't.
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	id, token := g["id"].(string), g["share_token"].(string)
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	req(t, app, "POST", "/api/onsave/join/"+token, "carol", `{"name":"Carol","phone":""}`)
	req(t, app, "POST", "/api/public/groups/"+token+"/join", "", `{"name":"Dan"}`) // no account: no reminder
	if st, _ := req(t, app, "POST", "/api/money/groups/"+id+"/start", "alice", `{"start_date":"`+today+`","today":"`+today+`"}`); st != 200 {
		t.Fatalf("start: %d", st)
	}
	req(t, app, "POST", "/api/onsave/groups/"+id+"/paid", "bob", `{"round":1,"method":"Zelle"}`)

	// Group 2 (weekly) starts tomorrow: Bob receives round 1, Alice pays.
	_, g2 := req(t, app, "POST", "/api/money/groups", "bob", `{"owner_name":"Bob","name":"Voyage","rules":"","currency":"USD","amount":"20","frequency":"weekly","include_me":true}`)
	req(t, app, "POST", "/api/onsave/join/"+g2["share_token"].(string), "alice", `{"name":"Alice","phone":""}`)
	tomorrow := now.AddDate(0, 0, 1).Format("2006-01-02")
	req(t, app, "POST", "/api/money/groups/"+g2["id"].(string)+"/start", "bob", `{"start_date":"`+tomorrow+`","today":"`+today+`"}`)

	// Before 13:00 UTC nothing goes out (and nothing is used up).
	if n, err := SendRoundReminders(ctx, ms, nil, time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, time.UTC)); err != nil || n != 0 {
		t.Fatalf("early: %d %v", n, err)
	}

	list, err := ms.DueReminders(ctx, at)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range list {
		got = append(got, r.UserID+":"+r.Kind+":"+r.GroupName)
	}
	sort.Strings(got)
	want := []string{"alice:pay_tomorrow:Voyage", "alice:receive_today:Likelemba ya ba Ndeko", "bob:receive_tomorrow:Voyage", "carol:pay_today:Likelemba ya ba Ndeko"}
	if len(got) != len(want) {
		t.Fatalf("reminders: %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("reminders: %v, want %v", got, want)
		}
	}
	// Each goes out once.
	if again, _ := ms.DueReminders(ctx, at); len(again) != 0 {
		t.Fatalf("sent twice: %+v", again)
	}

	// Wording.
	for _, r := range list {
		m := roundReminderMessage(r, "en")
		switch r.Kind {
		case "pay_today":
			if m.Title != "Round 1 of Likelemba ya ba Ndeko is due today" || m.Body != "Pay $100 to Eddy, then tap I paid." || m.URL != "/onsave/groups/"+id+"/pay" {
				t.Fatalf("pay today: %+v", m)
			}
		case "receive_today":
			if m.Title != "Your turn today in Likelemba ya ba Ndeko" || m.Body != "You receive $400 in round 1." {
				t.Fatalf("receive today: %+v", m)
			}
		case "pay_tomorrow":
			if m.Title != "Round 1 of Voyage is due tomorrow" || m.Body != "Pay $20 to Bob, then tap I paid." {
				t.Fatalf("pay tomorrow: %+v", m)
			}
		}
		if fr := roundReminderMessage(r, "fr"); r.Kind == "pay_today" && fr.Title != "Le tour 1 de Likelemba ya ba Ndeko est dû aujourd'hui" {
			t.Fatalf("fr: %+v", fr)
		}
	}
}
