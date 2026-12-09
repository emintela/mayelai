package routes

import (
	"testing"
	"time"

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

func TestFeedLikesComments(t *testing.T) {
	app, _, _ := moneyApp(t, 0, 0)
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	token := g["share_token"].(string)
	for _, u := range []string{"bob", "carol", "erin"} {
		req(t, app, "POST", "/api/onsave/join/"+token, u, `{"name":"`+u+`","phone":""}`)
	}
	req(t, app, "PUT", "/api/onsave/feed/settings", "alice", `{"visibility":"everyone","show_amounts":false}`)
	req(t, app, "PUT", "/api/onsave/feed/settings", "bob", `{"visibility":"everyone","show_amounts":false}`)

	_, out := req(t, app, "POST", "/api/money/requests", "alice",
		`{"kind":"gift","owner_name":"Alice","recipients":[{"name":"Bob"}],"amount":"20","currency":"USD","note":"Bon anniversaire"}`)
	r := out["requests"].([]any)[0].(map[string]any)
	req(t, app, "POST", "/api/money/requests/claim", "bob", `{"token":"`+r["share_token"].(string)+`"}`)
	item := "r:" + r["id"].(string)

	// Carol (connected) likes it; Dave (not connected) can't.
	if st, l := req(t, app, "PUT", "/api/onsave/feed/like", "carol", `{"item":"`+item+`","liked":true}`); st != 200 || l["likes"].(float64) != 1 || l["liked"] != true {
		t.Fatalf("carol like: %d %+v", st, l)
	}
	req(t, app, "PUT", "/api/onsave/feed/like", "carol", `{"item":"`+item+`","liked":true}`) // twice counts once
	if st, _ := req(t, app, "PUT", "/api/onsave/feed/like", "dave", `{"item":"`+item+`","liked":true}`); st != 404 {
		t.Fatalf("dave like: %d", st)
	}
	if st, _ := req(t, app, "PUT", "/api/onsave/feed/like", "carol", `{"item":"r:not-a-uuid","liked":true}`); st != 404 {
		t.Fatalf("bad item: %d", st)
	}

	// Comments: Carol (name hidden by default) and Erin.
	st, c := req(t, app, "POST", "/api/onsave/feed/comments", "carol", `{"item":"`+item+`","body":"  Joyeux anniversaire!  ","author_name":"Carol"}`)
	if st != 201 || c["body"] != "Joyeux anniversaire!" || c["author_you"] != true {
		t.Fatalf("carol comment: %d %+v", st, c)
	}
	carolComment := c["id"].(string)
	_, c = req(t, app, "POST", "/api/onsave/feed/comments", "erin", `{"item":"`+item+`","body":"Merci Alice","author_name":"Erin"}`)
	erinComment := c["id"].(string)
	if st, _ := req(t, app, "POST", "/api/onsave/feed/comments", "erin", `{"item":"`+item+`","body":"   ","author_name":"Erin"}`); st != 400 {
		t.Fatalf("empty comment: %d", st)
	}
	if st, _ := req(t, app, "POST", "/api/onsave/feed/comments", "dave", `{"item":"`+item+`","body":"hi","author_name":"Dave"}`); st != 404 {
		t.Fatalf("dave comment: %d", st)
	}
	if st, _ := req(t, app, "GET", "/api/onsave/feed/comments?item="+item, "dave", ""); st != 404 {
		t.Fatalf("dave reads comments: %d", st)
	}

	comments := func(user string) []map[string]any {
		_, out := req(t, app, "GET", "/api/onsave/feed/comments?item="+item, user, "")
		var list []map[string]any
		for _, x := range out["comments"].([]any) {
			list = append(list, x.(map[string]any))
		}
		return list
	}
	// Alice is involved: she sees who commented and can remove comments.
	if a := comments("alice"); len(a) != 2 || a[0]["author"] != "Carol" || a[0]["can_delete"] != true {
		t.Fatalf("alice comments: %+v", a)
	}
	// Erin isn't involved: Carol hides her name, so she's "Someone" to Erin.
	if e := comments("erin"); e[0]["author"] != "" || e[0]["author_hidden"] != true || e[0]["can_delete"] != false || e[1]["author_you"] != true {
		t.Fatalf("erin comments: %+v", e)
	}

	// Counts in the feed.
	it := findItem(feedItems(t, app, "alice", "mine"), "gift")
	if it == nil || it["likes"].(float64) != 1 || it["liked"] != false || it["comments"].(float64) != 2 {
		t.Fatalf("alice counts: %+v", it)
	}
	if it := findItem(feedItems(t, app, "carol", "all"), "gift"); it["liked"] != true {
		t.Fatalf("carol liked: %+v", it)
	}

	// Deleting: Erin can't remove Carol's, Alice (involved) can remove Erin's, Carol her own.
	if st, _ := req(t, app, "DELETE", "/api/onsave/feed/comments/"+carolComment, "erin", ""); st != 404 {
		t.Fatalf("erin deleted carol's: %d", st)
	}
	if st, _ := req(t, app, "DELETE", "/api/onsave/feed/comments/"+erinComment, "alice", ""); st != 200 {
		t.Fatalf("alice delete: %d", st)
	}
	if st, _ := req(t, app, "DELETE", "/api/onsave/feed/comments/"+carolComment, "carol", ""); st != 200 {
		t.Fatalf("carol delete: %d", st)
	}
	if len(comments("alice")) != 0 {
		t.Fatal("comments left")
	}

	// Unlike; group items can be liked too.
	if _, l := req(t, app, "PUT", "/api/onsave/feed/like", "carol", `{"item":"`+item+`","liked":false}`); l["likes"].(float64) != 0 {
		t.Fatalf("unlike: %+v", l)
	}
	joined := findItem(feedItems(t, app, "carol", "groups"), "joined")
	if joined == nil {
		t.Fatal("no group item")
	}
	if st, l := req(t, app, "PUT", "/api/onsave/feed/like", "carol", `{"item":"`+joined["id"].(string)+`","liked":true}`); st != 200 || l["likes"].(float64) != 1 {
		t.Fatalf("group like: %d %+v", st, l)
	}
	if st, _ := req(t, app, "PUT", "/api/onsave/feed/like", "dave", `{"item":"`+joined["id"].(string)+`","liked":true}`); st != 404 {
		t.Fatalf("outsider group like: %d", st)
	}
}

func TestFeedLikeAlerts(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	for _, u := range []string{"alice", "bob", "carol"} {
		body := `{"lang":"en","subscription":{"endpoint":"https://push.example/` + u + `","keys":{"p256dh":"BNcR","auth":"tBHI"}}}`
		if st, _ := req(t, app, "POST", "/api/push/subscribe", u, body); st != 200 {
			t.Fatalf("subscribe %s: %d", u, st)
		}
	}
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	token := g["share_token"].(string)
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	req(t, app, "POST", "/api/onsave/join/"+token, "carol", `{"name":"Carol","phone":""}`)
	req(t, app, "PUT", "/api/onsave/feed/settings", "alice", `{"visibility":"everyone","show_amounts":false}`)
	req(t, app, "PUT", "/api/onsave/feed/settings", "bob", `{"visibility":"everyone","show_amounts":false}`)
	_, out := req(t, app, "POST", "/api/money/requests", "alice",
		`{"kind":"gift","owner_name":"Alice","recipients":[{"name":"Bob"}],"amount":"20","currency":"USD","note":"Bon anniversaire"}`)
	r := out["requests"].([]any)[0].(map[string]any)
	req(t, app, "POST", "/api/money/requests/claim", "bob", `{"token":"`+r["share_token"].(string)+`"}`)
	item := "r:" + r["id"].(string)
	before := len(pushes.all())

	// Carol likes Alice's gift to Bob: Alice and Bob are told, Carol isn't.
	req(t, app, "PUT", "/api/onsave/feed/like", "carol", `{"item":"`+item+`","liked":true,"author_name":"Carol"}`)
	m := pushes.waitFor(t, "Carol liked your activity")
	if m.Body != "Bon anniversaire" || m.URL != "/onsave/activity" || m.Tag != "like-"+item {
		t.Fatalf("like alert: %+v", m)
	}
	waitCount := func(n int) {
		t.Helper()
		for i := 0; i < 100 && len(pushes.all())-before < n; i++ {
			time.Sleep(20 * time.Millisecond)
		}
		time.Sleep(100 * time.Millisecond)
		if got := len(pushes.all()) - before; got != n {
			t.Fatalf("alerts: got %d, want %d: %+v", got, n, pushes.all()[before:])
		}
	}
	waitCount(2) // alice and bob

	// Liking again while liked sends nothing; your own like doesn't alert you.
	req(t, app, "PUT", "/api/onsave/feed/like", "carol", `{"item":"`+item+`","liked":true,"author_name":"Carol"}`)
	req(t, app, "PUT", "/api/onsave/feed/like", "alice", `{"item":"`+item+`","liked":true,"author_name":"Alice"}`)
	waitCount(3) // only bob hears about Alice's like
	if pushes.all()[len(pushes.all())-1].Title != "Alice liked your activity" {
		t.Fatalf("last alert: %+v", pushes.all()[len(pushes.all())-1])
	}
	// Unliking sends nothing.
	req(t, app, "PUT", "/api/onsave/feed/like", "carol", `{"item":"`+item+`","liked":false}`)
	waitCount(3)
}
