package routes

import (
	"testing"

	"github.com/gofiber/fiber/v3"
)

func feedItems(t *testing.T, app *fiber.App, user, filter string) []map[string]any {
	t.Helper()
	st, out := req(t, app, "GET", "/api/onsave/feed?filter="+filter, user, "")
	if st != 200 {
		t.Fatalf("feed %s: %d %+v", user, st, out)
	}
	var items []map[string]any
	for _, x := range out["items"].([]any) {
		items = append(items, x.(map[string]any))
	}
	return items
}

func findItem(items []map[string]any, kind string) map[string]any {
	for _, it := range items {
		if it["kind"] == kind {
			return it
		}
	}
	return nil
}

func TestFeedPrivacy(t *testing.T) {
	app, _, _ := moneyApp(t, 0, 0)

	// Alice, Bob and Carol share a group, so they're connected. Dave isn't.
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	token := g["share_token"].(string)
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	req(t, app, "POST", "/api/onsave/join/"+token, "carol", `{"name":"Carol","phone":""}`)

	// Alice borrows $50 from Bob; the money moves.
	_, out := req(t, app, "POST", "/api/money/requests", "alice",
		`{"kind":"borrow","owner_name":"Alice","recipients":[{"name":"Bob"}],"amount":"50","currency":"USD","note":"School fees"}`)
	r := out["requests"].([]any)[0].(map[string]any)
	id, rtoken := r["id"].(string), r["share_token"].(string)
	req(t, app, "POST", "/api/money/requests/claim", "bob", `{"token":"`+rtoken+`"}`)
	pub := "/api/public/requests/" + rtoken

	// While it's pending, only Alice and Bob see it.
	if it := findItem(feedItems(t, app, "carol", "all"), "borrow"); it != nil {
		t.Fatalf("carol sees a pending request: %+v", it)
	}
	bobView := findItem(feedItems(t, app, "bob", "mine"), "borrow")
	if bobView == nil || bobView["needs_you"] != true || bobView["with_you"] != true || bobView["link"] != "/r/"+rtoken {
		t.Fatalf("bob's pending view: %+v", bobView)
	}

	req(t, app, "POST", pub+"/accept", "", `{}`)
	req(t, app, "POST", pub+"/sent", "", `{"method":"Zelle"}`)
	req(t, app, "POST", "/api/money/requests/"+id+"/received", "alice", "")

	// Defaults hide both names, so Carol sees nothing ("Someone … someone").
	if it := findItem(feedItems(t, app, "carol", "all"), "borrow"); it != nil {
		t.Fatalf("both hidden, still shown: %+v", it)
	}
	// Dave isn't connected and sees nothing at all.
	if items := feedItems(t, app, "dave", "all"); len(items) != 0 {
		t.Fatalf("dave sees: %+v", items)
	}

	// Alice shows her name: Carol sees "Alice borrowed from Someone", no amount, no note.
	if st, _ := req(t, app, "PUT", "/api/onsave/feed/settings", "alice", `{"visibility":"everyone","show_amounts":true}`); st != 200 {
		t.Fatalf("settings: %d", st)
	}
	it := findItem(feedItems(t, app, "carol", "friends"), "borrow")
	if it == nil || it["who"] != "Alice" || it["with"] != nil || it["with_hidden"] != true || it["amount_cents"] != nil || it["note"] != nil || it["link"] != nil {
		t.Fatalf("carol, bob hidden: %+v", it)
	}

	// Bob shows his name and amounts too: now everything shows.
	req(t, app, "PUT", "/api/onsave/feed/settings", "bob", `{"visibility":"everyone","show_amounts":true}`)
	it = findItem(feedItems(t, app, "carol", "all"), "borrow")
	if it == nil || it["with"] != "Bob" || it["amount_cents"].(float64) != 5000 || it["note"] != "School fees" || it["mine"] != false {
		t.Fatalf("carol, both shown: %+v", it)
	}
	if findItem(feedItems(t, app, "carol", "groups"), "borrow") != nil {
		t.Fatal("request in the groups filter")
	}

	// Bob makes this one private: Carol no longer sees it; Alice and Bob still do.
	if st, _ := req(t, app, "PUT", "/api/onsave/feed/requests/"+id, "bob", `{"visibility":"private"}`); st != 200 {
		t.Fatalf("item privacy: %d", st)
	}
	if it := findItem(feedItems(t, app, "carol", "all"), "borrow"); it != nil {
		t.Fatalf("private item shown: %+v", it)
	}
	mine := findItem(feedItems(t, app, "bob", "mine"), "borrow")
	if mine == nil || mine["privacy"] != "private" || mine["privacy_own"] != true {
		t.Fatalf("bob's own view: %+v", mine)
	}
	if mine := findItem(feedItems(t, app, "alice", "mine"), "borrow"); mine == nil || mine["privacy"] != "everyone" || mine["amount_cents"].(float64) != 5000 {
		t.Fatalf("alice's own view: %+v", mine)
	}

	// Only the people involved can change an item; bad values are refused.
	if st, _ := req(t, app, "PUT", "/api/onsave/feed/requests/"+id, "carol", `{"visibility":"everyone"}`); st != 404 {
		t.Fatalf("carol changed bob's item: %d", st)
	}
	if st, _ := req(t, app, "PUT", "/api/onsave/feed/requests/"+id, "bob", `{"visibility":"loud"}`); st != 400 {
		t.Fatalf("bad item value: %d", st)
	}
	if st, _ := req(t, app, "PUT", "/api/onsave/feed/settings", "bob", `{"visibility":"loud"}`); st != 400 {
		t.Fatalf("bad setting: %d", st)
	}

	// Group events: Carol (default: hide name) joins as "Someone" for others,
	// a private member disappears, and the person sees themselves.
	req(t, app, "PUT", "/api/onsave/feed/settings", "bob", `{"visibility":"private","show_amounts":false}`)
	for _, it := range feedItems(t, app, "alice", "groups") {
		if it["group"] != true {
			t.Fatalf("non-group item in groups: %+v", it)
		}
		if it["who"] == "Bob" {
			t.Fatalf("private member shown: %+v", it)
		}
		if it["who"] == "Carol" {
			t.Fatalf("hidden member named: %+v", it)
		}
	}
	var carolSelf bool
	for _, it := range feedItems(t, app, "carol", "mine") {
		if it["kind"] == "joined" && it["who"] == "Carol" && it["who_you"] == true {
			carolSelf = true
		}
	}
	if !carolSelf {
		t.Fatal("carol doesn't see her own join")
	}
	if _, s := req(t, app, "GET", "/api/onsave/feed/settings", "carol", ""); s["visibility"] != "hide_name" || s["chosen"] != false {
		t.Fatalf("carol defaults: %+v", s)
	}
}
