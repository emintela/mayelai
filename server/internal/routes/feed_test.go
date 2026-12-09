package routes

import (
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"mayelai/server/internal/push"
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

func countTitles(p *pushLog, text string) int {
	n := 0
	for _, m := range p.all() {
		if strings.Contains(m.Title, text) {
			n++
		}
	}
	return n
}

func subscribeAll(t *testing.T, app *fiber.App, users ...string) {
	t.Helper()
	for _, u := range users {
		body := `{"lang":"en","subscription":{"endpoint":"https://push.example/` + u + `","keys":{"p256dh":"BNcR","auth":"tBHI"}}}`
		if st, _ := req(t, app, "POST", "/api/push/subscribe", u, body); st != 200 {
			t.Fatalf("subscribe %s: %d", u, st)
		}
	}
}

func TestHelpPosts(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob", "carol", "dave")
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	token := g["share_token"].(string)
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	req(t, app, "POST", "/api/onsave/join/"+token, "carol", `{"name":"Carol","phone":""}`)

	// Carol turns help alerts off; saving privacy later without alert fields keeps that.
	req(t, app, "PUT", "/api/onsave/feed/settings", "carol", `{"visibility":"hide_name","show_amounts":false,"alert_friend_help":false}`)
	req(t, app, "PUT", "/api/onsave/feed/settings", "carol", `{"visibility":"everyone","show_amounts":false}`)
	if _, s := req(t, app, "GET", "/api/onsave/feed/settings", "carol", ""); s["alert_friend_help"] != false || s["alert_friend_activity"] != false || s["visibility"] != "everyone" {
		t.Fatalf("carol settings: %+v", s)
	}
	if _, s := req(t, app, "GET", "/api/onsave/feed/settings", "bob", ""); s["alert_friend_help"] != true || s["alert_friend_activity"] != false {
		t.Fatalf("bob defaults: %+v", s)
	}

	// Alice asks her friends for $400.
	if st, _ := req(t, app, "POST", "/api/onsave/help", "alice", `{"owner_name":"","amount":"400","currency":"USD","note":"x"}`); st != 400 {
		t.Fatalf("no name: %d", st)
	}
	st, p := req(t, app, "POST", "/api/onsave/help", "alice", `{"owner_name":"Alice","amount":"400","currency":"USD","note":"Car repair"}`)
	if st != 201 || p["status"] != "open" {
		t.Fatalf("create: %d %+v", st, p)
	}
	post := p["id"].(string)
	m := pushes.waitFor(t, "Alice is asking friends for help")
	if m.Body != "$400.00 · Car repair" && !strings.Contains(m.Body, "Car repair") {
		t.Fatalf("help alert: %+v", m)
	}
	time.Sleep(150 * time.Millisecond)
	if n := countTitles(pushes, "Alice is asking friends for help"); n != 1 { // bob only: carol off, dave not a friend
		t.Fatalf("help alerts: %d", n)
	}

	// Bob sees it; Dave doesn't.
	it := findItem(feedItems(t, app, "bob", "friends"), "help_post")
	if it == nil || it["who"] != "Alice" || it["open"] != true || it["amount_cents"].(float64) != 40000 || it["raised_cents"].(float64) != 0 || it["mine"] != false {
		t.Fatalf("bob sees: %+v", it)
	}
	if findItem(feedItems(t, app, "dave", "all"), "help_post") != nil {
		t.Fatal("dave sees the post")
	}
	if own := findItem(feedItems(t, app, "alice", "mine"), "help_post"); own == nil || own["who_you"] != true {
		t.Fatalf("alice's own: %+v", own)
	}

	// Bob helps: he gets his own help request (the same one if he taps again).
	st, r := req(t, app, "POST", "/api/onsave/help/"+post+"/respond", "bob", `{"name":"Bob"}`)
	if st != 200 || r["token"] == "" {
		t.Fatalf("respond: %d %+v", st, r)
	}
	tok := r["token"].(string)
	if _, again := req(t, app, "POST", "/api/onsave/help/"+post+"/respond", "bob", `{"name":"Bob"}`); again["token"] != tok {
		t.Fatalf("second respond: %+v", again)
	}
	for _, u := range []string{"dave", "alice"} {
		if st, _ := req(t, app, "POST", "/api/onsave/help/"+post+"/respond", u, `{"name":"X"}`); st != 404 {
			t.Fatalf("%s respond: %d", u, st)
		}
	}
	pub := "/api/public/requests/" + tok
	if _, pr := req(t, app, "GET", pub, "", ""); pr["kind"] != "help" || pr["amount_cents"].(float64) != 40000 || pr["owner_name"] != "Alice" {
		t.Fatalf("bob's request: %+v", pr)
	}
	req(t, app, "POST", pub+"/counter", "", `{"amount":"150","note":"I can do 150"}`)
	if m := pushes.waitFor(t, "Bob offers $150 for your help request"); m.Body != "I can do 150" {
		t.Fatalf("offer alert: %+v", m)
	}
	_, mine := req(t, app, "GET", "/api/money/requests", "alice", "")
	var reqID string
	for _, x := range mine["mine"].([]any) {
		reqID = x.(map[string]any)["id"].(string)
	}
	req(t, app, "POST", "/api/money/requests/"+reqID+"/accept_counter", "alice", "")
	req(t, app, "POST", pub+"/sent", "", `{"method":"Zelle"}`)
	if m := pushes.waitFor(t, "Bob helped with $150 on your help request"); m.Body != "Sent by Zelle. Confirm when you receive it." {
		t.Fatalf("helped alert: %+v", m)
	}
	// Alice confirms she received it: Bob is thanked.
	if st, _ := req(t, app, "POST", "/api/money/requests/"+reqID+"/received", "alice", ""); st != 200 {
		t.Fatalf("received: %d", st)
	}
	if m := pushes.waitFor(t, "Alice received your help: $150"); m.Body != "Thank you for helping!" || m.URL != "/r/"+tok {
		t.Fatalf("received alert: %+v", m)
	}
	it = findItem(feedItems(t, app, "bob", "friends"), "help_post")
	if it["raised_cents"].(float64) != 15000 || it["helpers"].(float64) != 1 || it["link"] != "/r/"+tok {
		t.Fatalf("after help: %+v", it)
	}

	// A comment on the post alerts Alice (not the commenter).
	before := countTitles(pushes, "commented on your help request")
	if st, _ := req(t, app, "POST", "/api/onsave/feed/comments", "bob", `{"item":"h:`+post+`","body":"Courage Alice!","author_name":"Bob"}`); st != 201 {
		t.Fatalf("comment on post: %d", st)
	}
	cm := pushes.waitFor(t, "Bob commented on your help request")
	if cm.Body != "Courage Alice!" || cm.URL != "/onsave/activity" {
		t.Fatalf("comment alert: %+v", cm)
	}
	req(t, app, "POST", "/api/onsave/feed/comments", "alice", `{"item":"h:`+post+`","body":"Merci Bob","author_name":"Alice"}`)
	time.Sleep(150 * time.Millisecond)
	if n := countTitles(pushes, "commented on your help request") - before; n != 1 {
		t.Fatalf("comment alerts: %d", n)
	}

	// Likes work on posts; closing stops new answers.
	if st, _ := req(t, app, "PUT", "/api/onsave/feed/like", "bob", `{"item":"h:`+post+`","liked":true}`); st != 200 {
		t.Fatalf("like post: %d", st)
	}
	if st, _ := req(t, app, "POST", "/api/onsave/help/"+post+"/close", "bob", ""); st != 404 {
		t.Fatalf("bob closes: %d", st)
	}
	if st, _ := req(t, app, "POST", "/api/onsave/help/"+post+"/close", "alice", ""); st != 200 {
		t.Fatalf("close: %d", st)
	}
	if st, _ := req(t, app, "POST", "/api/onsave/help/"+post+"/close", "alice", ""); st != 409 {
		t.Fatalf("close twice: %d", st)
	}
	if st, _ := req(t, app, "POST", "/api/onsave/help/"+post+"/respond", "carol", `{"name":"Carol"}`); st != 409 {
		t.Fatalf("respond after close: %d", st)
	}
	if it := findItem(feedItems(t, app, "bob", "all"), "help_post"); it["open"] == true {
		t.Fatalf("still open: %+v", it)
	}
	// At most three open at once.
	for i := 0; i < 3; i++ {
		if st, _ := req(t, app, "POST", "/api/onsave/help", "alice", `{"owner_name":"Alice","amount":"10","currency":"USD","note":""}`); st != 201 {
			t.Fatalf("post %d: %d", i, st)
		}
	}
	if st, _ := req(t, app, "POST", "/api/onsave/help", "alice", `{"owner_name":"Alice","amount":"10","currency":"USD","note":""}`); st != 400 {
		t.Fatalf("fourth open post: %d", st)
	}
}

func TestFriendActivityAlerts(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob", "carol", "erin")
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	token := g["share_token"].(string)
	for _, u := range []string{"bob", "carol", "erin"} {
		req(t, app, "POST", "/api/onsave/join/"+token, u, `{"name":"`+u+`","phone":""}`)
	}
	req(t, app, "PUT", "/api/onsave/feed/settings", "alice", `{"visibility":"everyone","show_amounts":false}`)
	req(t, app, "PUT", "/api/onsave/feed/settings", "erin", `{"visibility":"hide_name","show_amounts":false,"alert_friend_activity":true}`)

	// Alice gives money to someone without an account: Erin (opted in) hears
	// "Alice gave money to someone"; Carol (not opted in) doesn't; Alice isn't told.
	req(t, app, "POST", "/api/money/requests", "alice",
		`{"kind":"gift","owner_name":"Alice","recipients":[{"name":"Tantine"}],"amount":"20","currency":"USD","note":"Pour le marché"}`)
	m := pushes.waitFor(t, "Alice gave money to someone")
	if m.Body != "Tap to see it." || !strings.HasPrefix(m.Tag, "friend-r:") { // the note stays hidden: the other person shows as "someone"
		t.Fatalf("activity alert: %+v", m)
	}
	time.Sleep(200 * time.Millisecond)
	if n := countTitles(pushes, "gave money"); n != 1 {
		t.Fatalf("activity alerts: %d", n)
	}

	// A private gift alerts nobody.
	req(t, app, "PUT", "/api/onsave/feed/settings", "alice", `{"visibility":"private","show_amounts":false}`)
	req(t, app, "POST", "/api/money/requests", "alice",
		`{"kind":"gift","owner_name":"Alice","recipients":[{"name":"Papa"}],"amount":"30","currency":"USD","note":"Secret"}`)
	time.Sleep(300 * time.Millisecond)
	if n := countTitles(pushes, "gave money"); n != 1 {
		t.Fatalf("private gift alerted: %d", n)
	}
}

func TestFriendGroups(t *testing.T) {
	app, _, _ := moneyApp(t, 0, 0)
	// Alice and Bob are connected through a running group.
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	req(t, app, "POST", "/api/onsave/join/"+g["share_token"].(string), "bob", `{"name":"Bob","phone":""}`)

	// Alice starts a second group: Bob sees it to join; Dave (not connected) doesn't.
	_, g2 := req(t, app, "POST", "/api/money/groups", "alice", `{"owner_name":"Alice","name":"Mariage","rules":"","currency":"USD","amount":"50","frequency":"weekly","include_me":true}`)
	list := func(user string) []any {
		st, out := req(t, app, "GET", "/api/onsave/friend-groups", user, "")
		if st != 200 {
			t.Fatalf("friend groups %s: %d", user, st)
		}
		return out["groups"].([]any)
	}
	l := list("bob")
	if len(l) != 1 || l[0].(map[string]any)["name"] != "Mariage" || l[0].(map[string]any)["share_token"] != g2["share_token"] {
		t.Fatalf("bob: %+v", l)
	}
	if len(list("dave")) != 0 || len(list("alice")) != 0 {
		t.Fatal("dave or alice sees friend groups")
	}
	// Once Bob joins, it's his group, not a friend's.
	req(t, app, "POST", "/api/onsave/join/"+g2["share_token"].(string), "bob", `{"name":"Bob","phone":""}`)
	if len(list("bob")) != 0 {
		t.Fatal("joined group still listed")
	}
	// The organizer can hide a group from friends, at creation or later.
	_, g4 := req(t, app, "POST", "/api/money/groups", "alice", `{"owner_name":"Alice","name":"Secret","rules":"","currency":"USD","amount":"20","frequency":"monthly","include_me":true,"friends_can_see":false}`)
	if g4["friends_can_see"] != false || len(list("bob")) != 0 {
		t.Fatalf("hidden at creation: %+v / %+v", g4["friends_can_see"], list("bob"))
	}
	if st, p := req(t, app, "PATCH", "/api/money/groups/"+g4["id"].(string), "alice", `{"friends_can_see":true}`); st != 200 || p["friends_can_see"] != true {
		t.Fatalf("show to friends: %d %+v", st, p)
	}
	if l := list("bob"); len(l) != 1 || l[0].(map[string]any)["name"] != "Secret" {
		t.Fatalf("shown after switch: %+v", l)
	}
	req(t, app, "PATCH", "/api/money/groups/"+g4["id"].(string), "alice", `{"friends_can_see":false}`)
	if st, _ := req(t, app, "PATCH", "/api/money/groups/"+g4["id"].(string), "bob", `{"friends_can_see":true}`); st != 404 {
		t.Fatalf("bob changed alice's group: %d", st)
	}
	if len(list("bob")) != 0 {
		t.Fatal("hidden group listed")
	}

	// Organizers who chose "Only me" aren't listed.
	req(t, app, "POST", "/api/money/groups", "alice", `{"owner_name":"Alice","name":"Voyage","rules":"","currency":"USD","amount":"20","frequency":"monthly","include_me":true}`)
	if len(list("bob")) != 1 {
		t.Fatal("new group not listed")
	}
	req(t, app, "PUT", "/api/onsave/feed/settings", "alice", `{"visibility":"private","show_amounts":false}`)
	if len(list("bob")) != 0 {
		t.Fatal("private organizer listed")
	}
}

func TestJoinAlerts(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob")
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	token := g["share_token"].(string)

	// Bob joins with his account: Alice is told, with the new member count.
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	m := pushes.waitFor(t, "Bob joined Likelemba ya ba Ndeko")
	if m.Body != "2 members now. Tap to see the payout order." || m.URL != "/onsave/groups/"+g["id"].(string) {
		t.Fatalf("join alert: %+v", m)
	}
	// Joining again isn't news.
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	// Carol joins through the link without an account.
	memberReq(t, app, "POST", "/api/public/groups/"+token+"/join", "", `{"name":"Carol"}`)
	pushes.waitFor(t, "Carol joined Likelemba ya ba Ndeko")
	time.Sleep(150 * time.Millisecond)
	if n := countTitles(pushes, "joined"); n != 2 {
		t.Fatalf("join alerts: %d", n)
	}
}

func TestJoinApproval(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob")
	_, g := req(t, app, "POST", "/api/money/groups", "alice",
		`{"owner_name":"Alice","name":"Mariage","rules":"","currency":"USD","amount":"50","frequency":"weekly","include_me":true,"join_approval":true}`)
	if g["join_approval"] != true {
		t.Fatalf("created: %+v", g["join_approval"])
	}
	id, token := g["id"].(string), g["share_token"].(string)

	// Bob asks with his account: a request, not a membership.
	st, out := req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	if st != 202 || out["pending"] != true || out["member_token"] == "" {
		t.Fatalf("bob asks: %d %+v", st, out)
	}
	bobToken := out["member_token"].(string)
	if m := pushes.waitFor(t, "Bob asks to join Mariage"); m.Body != "Tap to accept or decline." || m.URL != "/onsave/groups/"+id {
		t.Fatalf("ask alert: %+v", m)
	}
	if st, again := req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`); st != 202 || again["member_token"] != bobToken {
		t.Fatalf("ask again: %d %+v", st, again)
	}
	if st, _ := req(t, app, "GET", "/api/onsave/groups/"+id, "bob", ""); st != 404 {
		t.Fatalf("bob sees the group before approval: %d", st)
	}

	// Carol asks without an account; her link shows the request.
	st, j := memberReq(t, app, "POST", "/api/public/groups/"+token+"/join", "", `{"name":"Carol"}`)
	if st != 201 || j["pending"] != true {
		t.Fatalf("carol asks: %d %+v", st, j)
	}
	carolToken := j["member_token"].(string)
	_, pg := memberReq(t, app, "GET", "/api/public/groups/"+token, carolToken, "")
	if pg["you"] != nil || pg["request"].(map[string]any)["status"] != "pending" || pg["member_count"].(float64) != 1 {
		t.Fatalf("carol's view: %+v", pg)
	}
	pushes.waitFor(t, "Carol asks to join Mariage")
	time.Sleep(150 * time.Millisecond)
	if n := countTitles(pushes, "asks to join"); n != 2 {
		t.Fatalf("ask alerts: %d", n)
	}

	// Only the organizer sees and decides requests.
	_, rl := req(t, app, "GET", "/api/money/groups/"+id+"/requests", "alice", "")
	reqs := rl["requests"].([]any)
	if len(reqs) != 2 || reqs[0].(map[string]any)["name"] != "Bob" || reqs[0].(map[string]any)["has_app"] != true || reqs[1].(map[string]any)["has_app"] != false {
		t.Fatalf("requests: %+v", rl)
	}
	bobReq, carolReq := reqs[0].(map[string]any)["id"].(string), reqs[1].(map[string]any)["id"].(string)
	if st, _ := req(t, app, "GET", "/api/money/groups/"+id+"/requests", "bob", ""); st != 404 {
		t.Fatalf("bob lists requests: %d", st)
	}
	if st, _ := req(t, app, "POST", "/api/money/groups/"+id+"/requests/"+bobReq+"/accept", "bob", ""); st != 404 {
		t.Fatalf("bob accepts himself: %d", st)
	}

	// Alice accepts Bob: he's a member and is told.
	st, dec := req(t, app, "POST", "/api/money/groups/"+id+"/requests/"+bobReq+"/accept", "alice", "")
	if st != 200 || dec["group"].(map[string]any)["member_count"].(float64) != 2 || dec["request"].(map[string]any)["status"] != "accepted" {
		t.Fatalf("accept: %d %+v", st, dec)
	}
	if m := pushes.waitFor(t, "You're in Mariage!"); m.URL != "/onsave/groups/"+id {
		t.Fatalf("accepted alert: %+v", m)
	}
	if st, bg := req(t, app, "GET", "/api/onsave/groups/"+id, "bob", ""); st != 200 || bg["you"] == nil {
		t.Fatalf("bob after accept: %d %+v", st, bg)
	}
	if st, _ := req(t, app, "POST", "/api/money/groups/"+id+"/requests/"+bobReq+"/accept", "alice", ""); st != 409 {
		t.Fatalf("accept twice: %d", st)
	}

	// Alice declines Carol: her link says so and she isn't a member.
	req(t, app, "POST", "/api/money/groups/"+id+"/requests/"+carolReq+"/decline", "alice", "")
	_, pg = memberReq(t, app, "GET", "/api/public/groups/"+token, carolToken, "")
	if pg["you"] != nil || pg["request"].(map[string]any)["status"] != "declined" || pg["member_count"].(float64) != 2 {
		t.Fatalf("carol declined: %+v", pg)
	}

	// Turning approval off: people join directly again.
	req(t, app, "PATCH", "/api/money/groups/"+id, "alice", `{"join_approval":false}`)
	if st, _ := memberReq(t, app, "POST", "/api/public/groups/"+token+"/join", "", `{"name":"Dan"}`); st != 201 {
		t.Fatalf("dan joins: %d", st)
	}
	if _, pg := memberReq(t, app, "GET", "/api/public/groups/"+token, "", ""); pg["member_count"].(float64) != 3 {
		t.Fatalf("after direct join: %+v", pg["member_count"])
	}
}

func TestStartAlerts(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob", "carol")
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	id, token := g["id"].(string), g["share_token"].(string)
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	req(t, app, "POST", "/api/onsave/join/"+token, "carol", `{"name":"Carol","phone":""}`)
	start := time.Now().AddDate(0, 0, 3)
	if st, _ := req(t, app, "POST", "/api/money/groups/"+id+"/start", "alice", `{"start_date":"`+start.Format("2006-01-02")+`"}`); st != 200 {
		t.Fatalf("start: %d", st)
	}
	// Order: Eddy (organizer) 1, Bob 2, Carol 3. Bob and Carol are told; Alice isn't.
	day1 := start.Format("Jan 2, 2006")
	m := pushes.waitFor(t, "Likelemba ya ba Ndeko has started")
	if !strings.HasPrefix(m.Body, "Round 1 on "+day1+": $100 to ") || !strings.Contains(m.Body, " You receive $300 in round ") || m.URL != "/onsave/groups/"+id {
		t.Fatalf("start alert: %+v", m)
	}
	time.Sleep(150 * time.Millisecond)
	if n := countTitles(pushes, "has started"); n != 2 {
		t.Fatalf("start alerts: %d", n)
	}
}

func TestPayoutAlerts(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob", "carol")
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	id, token := g["id"].(string), g["share_token"].(string)
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	req(t, app, "POST", "/api/onsave/join/"+token, "carol", `{"name":"Carol","phone":""}`)
	today := time.Now().Format("2006-01-02")
	req(t, app, "POST", "/api/money/groups/"+id+"/start", "alice", `{"start_date":"`+today+`","today":"`+today+`"}`)
	payout := func(round string) {
		t.Helper()
		if st, out := req(t, app, "POST", "/api/money/groups/"+id+"/payouts", "alice", `{"round":`+round+`,"paid":true}`); st != 200 {
			t.Fatalf("payout %s: %d %+v", round, st, out)
		}
	}
	// Round 1 (to Eddy, the organizer): Bob is next, Carol hears what's next.
	payout("1")
	m := pushes.waitFor(t, "Round 1 of Likelemba ya ba Ndeko is complete")
	if !strings.HasPrefix(m.Body, "Eddy received $300. Next: ") {
		t.Fatalf("round 1: %+v", m)
	}
	time.Sleep(150 * time.Millisecond)
	var yourTurn, toBob int
	for _, x := range pushes.all() {
		if strings.Contains(x.Body, "Next: your turn in round 2") {
			yourTurn++
		}
		if strings.Contains(x.Body, "$100 to Bob.") {
			toBob++
		}
	}
	if yourTurn != 1 || toBob != 1 || countTitles(pushes, "Round 1 of") != 2 {
		t.Fatalf("round 1 alerts: your turn %d, to bob %d, all %+v", yourTurn, toBob, pushes.all())
	}
	// Marking it again isn't news.
	payout("1")
	// Round 2: Bob gets congratulations.
	payout("2")
	if m := pushes.waitFor(t, "You received the pot from Likelemba ya ba Ndeko"); m.Body != "$300 for round 2. Congratulations!" {
		t.Fatalf("recipient: %+v", m)
	}
	// Last round: Carol receives, Bob hears the group is complete.
	payout("3")
	var done *push.Message
	for i := 0; i < 100 && done == nil; i++ {
		for _, x := range pushes.all() {
			if x.Title == "Likelemba ya ba Ndeko is complete" {
				x := x
				done = &x
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if done == nil || !strings.Contains(done.Body, "Everyone has had their turn") {
		t.Fatalf("complete: %+v / %+v", done, pushes.all())
	}
	time.Sleep(150 * time.Millisecond)
	if n := countTitles(pushes, "Round 1 of"); n != 2 {
		t.Fatalf("repeat payout alerted: %d", n)
	}
}

func TestPaidAlerts(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob")
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	id, token := g["id"].(string), g["share_token"].(string)
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	_, j := memberReq(t, app, "POST", "/api/public/groups/"+token+"/join", "", `{"name":"Carol"}`)
	carol := j["member_token"].(string)
	today := time.Now().Format("2006-01-02")
	req(t, app, "POST", "/api/money/groups/"+id+"/start", "alice", `{"start_date":"`+today+`","today":"`+today+`"}`)

	// Bob (app) says he paid: Alice is asked to confirm.
	req(t, app, "POST", "/api/onsave/groups/"+id+"/paid", "bob", `{"round":1,"method":"Zelle"}`)
	m := pushes.waitFor(t, "Bob says they paid round 1 of Likelemba ya ba Ndeko")
	if m.Body != "$100 by Zelle. Tap to confirm you received it." || m.URL != "/onsave/groups/"+id {
		t.Fatalf("paid alert: %+v", m)
	}
	// Saying it again isn't news.
	req(t, app, "POST", "/api/onsave/groups/"+id+"/paid", "bob", `{"round":1,"method":"Cash App"}`)
	// Carol (personal link, no account) says she paid.
	if st, _ := memberReq(t, app, "POST", "/api/public/groups/"+token+"/paid", carol, `{"round":1,"method":""}`); st != 200 {
		t.Fatalf("carol paid: %d", st)
	}
	if m := pushes.waitFor(t, "Carol says they paid round 1"); m.Body != "$100. Tap to confirm you received it." {
		t.Fatalf("carol alert: %+v", m)
	}
	// The organizer marking their own payment isn't announced to themselves.
	req(t, app, "POST", "/api/onsave/groups/"+id+"/paid", "alice", `{"round":1,"method":""}`)
	time.Sleep(150 * time.Millisecond)
	if n := countTitles(pushes, "says they paid"); n != 2 {
		t.Fatalf("paid alerts: %d", n)
	}
}

func TestConfirmedAlerts(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob")
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	id, token := g["id"].(string), g["share_token"].(string)
	_, bg := req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	bobID := bg["you"].(map[string]any)["id"].(string)
	today := time.Now().Format("2006-01-02")
	req(t, app, "POST", "/api/money/groups/"+id+"/start", "alice", `{"start_date":"`+today+`","today":"`+today+`"}`)
	confirm := func(status string) {
		t.Helper()
		if st, out := req(t, app, "POST", "/api/money/groups/"+id+"/payments", "alice", `{"member_id":"`+bobID+`","round":1,"status":"`+status+`","method":""}`); st != 200 {
			t.Fatalf("%s: %d %+v", status, st, out)
		}
	}
	// Bob says he paid, Alice confirms: Bob is told.
	req(t, app, "POST", "/api/onsave/groups/"+id+"/paid", "bob", `{"round":1,"method":"Zelle"}`)
	confirm("received")
	m := pushes.waitFor(t, "Eddy confirmed your $100 for round 1")
	if m.Body != "Likelemba ya ba Ndeko: you're all set for this round. Thank you!" || m.URL != "/onsave/groups/"+id {
		t.Fatalf("confirmed alert: %+v", m)
	}
	// Confirming again isn't news; marking "sent" isn't a confirmation.
	confirm("received")
	confirm("sent")
	time.Sleep(150 * time.Millisecond)
	if n := countTitles(pushes, "confirmed your"); n != 1 {
		t.Fatalf("confirmed alerts: %d", n)
	}
}

func TestGroupCommentAlerts(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob", "carol")
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	token := g["share_token"].(string)
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	req(t, app, "POST", "/api/onsave/join/"+token, "carol", `{"name":"Carol","phone":""}`)
	req(t, app, "PUT", "/api/onsave/feed/settings", "bob", `{"visibility":"everyone","show_amounts":false}`)

	// Carol comments on "Bob joined": Bob (it's about him) and Alice (organizer) are told.
	var item string
	for _, it := range feedItems(t, app, "carol", "groups") {
		if it["kind"] == "joined" && it["who"] == "Bob" {
			item = it["id"].(string)
		}
	}
	if item == "" {
		t.Fatal("no join item")
	}
	req(t, app, "POST", "/api/onsave/feed/comments", "carol", `{"item":"`+item+`","body":"Bienvenue Bob!","author_name":"Carol"}`)
	if m := pushes.waitFor(t, "Carol commented in Likelemba ya ba Ndeko"); m.Body != "Bienvenue Bob!" {
		t.Fatalf("organizer alert: %+v", m)
	}
	pushes.waitFor(t, "Carol commented on your activity")
	// The organizer commenting doesn't alert themselves.
	req(t, app, "POST", "/api/onsave/feed/comments", "alice", `{"item":"`+item+`","body":"Bienvenue!","author_name":"Eddy"}`)
	time.Sleep(150 * time.Millisecond)
	if n := countTitles(pushes, "commented in"); n != 1 {
		t.Fatalf("organizer alerts: %d", n)
	}
}

func TestGroupChat(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob")
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	id, token := g["id"].(string), g["share_token"].(string)
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	chat := "/api/onsave/groups/" + id + "/messages"
	unread := func(user string) float64 {
		_, out := req(t, app, "GET", "/api/onsave/groups", user, "")
		return out["groups"].([]any)[0].(map[string]any)["unread_messages"].(float64)
	}

	// Bob writes; Alice (organizer) is told and sees it unread.
	st, m := req(t, app, "POST", chat, "bob", `{"body":"  Mbote bandeko!  "}`)
	if st != 201 || m["author_name"] != "Bob" || m["body"] != "Mbote bandeko!" || m["mine"] != true {
		t.Fatalf("post: %d %+v", st, m)
	}
	bobMsg := m["id"].(string)
	var a *push.Message
	for i := 0; i < 100 && a == nil; i++ {
		for _, x := range pushes.all() {
			if x.Body == "Bob: Mbote bandeko!" {
				x := x
				a = &x
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if a == nil || a.Title != "Likelemba ya ba Ndeko" || a.URL != "/onsave/groups/"+id+"/chat" {
		t.Fatalf("chat alert: %+v / %+v", a, pushes.all())
	}
	if unread("alice") != 1 || unread("bob") != 0 {
		t.Fatal("unread counts")
	}
	_, page := req(t, app, "GET", chat, "alice", "")
	msgs := page["messages"].([]any)
	if len(msgs) != 1 || msgs[0].(map[string]any)["mine"] != false || msgs[0].(map[string]any)["can_delete"] != true || page["organizer"] != true {
		t.Fatalf("alice reads: %+v", page)
	}
	if unread("alice") != 0 {
		t.Fatal("still unread after reading")
	}

	// Outsiders can't read or write; empty messages are refused.
	if st, _ := req(t, app, "GET", chat, "dave", ""); st != 404 {
		t.Fatalf("dave reads: %d", st)
	}
	if st, _ := req(t, app, "POST", chat, "dave", `{"body":"hi"}`); st != 404 {
		t.Fatalf("dave writes: %d", st)
	}
	if st, _ := req(t, app, "POST", chat, "bob", `{"body":"   "}`); st != 400 {
		t.Fatalf("empty: %d", st)
	}

	// Alice replies (as the organizer's name); Bob can't delete it, Alice can delete Bob's.
	_, am := req(t, app, "POST", chat, "alice", `{"body":"Mbote Bob"}`)
	if am["author_name"] != "Eddy" {
		t.Fatalf("organizer name: %+v", am)
	}
	if st, _ := req(t, app, "DELETE", chat+"/"+am["id"].(string), "bob", ""); st != 404 {
		t.Fatalf("bob deletes alice's: %d", st)
	}
	if st, _ := req(t, app, "DELETE", chat+"/"+bobMsg, "alice", ""); st != 200 {
		t.Fatalf("alice deletes bob's: %d", st)
	}

	// Muted: no more alerts for Alice.
	req(t, app, "PUT", "/api/onsave/groups/"+id+"/chat-mute", "alice", `{"muted":true}`)
	before := len(pushes.all())
	req(t, app, "POST", chat, "bob", `{"body":"Encore moi"}`)
	time.Sleep(200 * time.Millisecond)
	for _, x := range pushes.all()[before:] {
		if strings.HasPrefix(x.Body, "Bob: Encore") {
			t.Fatalf("muted but alerted: %+v", x)
		}
	}
	if _, p := req(t, app, "GET", chat, "alice", ""); p["muted"] != true {
		t.Fatalf("muted flag: %+v", p["muted"])
	}

	// Too fast: at most 20 a minute.
	var last int
	for i := 0; i < 20; i++ {
		last, _ = req(t, app, "POST", chat, "bob", `{"body":"spam"}`)
	}
	if last != 400 {
		t.Fatalf("rate limit: %d", last)
	}
}

func TestChatMentions(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob", "carol")
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	id, token := g["id"].(string), g["share_token"].(string)
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob Kalala","phone":""}`)
	req(t, app, "POST", "/api/onsave/join/"+token, "carol", `{"name":"Carol","phone":""}`)
	chat := "/api/onsave/groups/" + id + "/messages"

	// Bob mutes the chat, then Carol mentions him by first name: he's still told.
	req(t, app, "PUT", "/api/onsave/groups/"+id+"/chat-mute", "bob", `{"muted":true}`)
	req(t, app, "POST", chat, "carol", `{"body":"@Bob tu as payé le tour 1?"}`)
	if m := pushes.waitFor(t, "Carol mentioned you in Likelemba ya ba Ndeko"); m.Body != "@Bob tu as payé le tour 1?" || m.URL != "/onsave/groups/"+id+"/chat" {
		t.Fatalf("mention alert: %+v", m)
	}
	// Alice (organizer, "Eddy") gets the ordinary chat alert, not a mention.
	time.Sleep(150 * time.Millisecond)
	if n := countTitles(pushes, "mentioned you"); n != 1 {
		t.Fatalf("mention alerts: %d", n)
	}
	var plain int
	for _, x := range pushes.all() {
		if x.Body == "Carol: @Bob tu as payé le tour 1?" {
			plain++
		}
	}
	if plain != 1 { // only Alice: Bob was mentioned, Carol wrote it
		t.Fatalf("plain alerts: %d", plain)
	}
	// Mentioning the organizer by name; mentioning yourself does nothing.
	req(t, app, "POST", chat, "bob", `{"body":"Merci @Eddy et @Bob Kalala"}`)
	pushes.waitFor(t, "Bob Kalala mentioned you in")
	time.Sleep(150 * time.Millisecond)
	if n := countTitles(pushes, "mentioned you"); n != 2 {
		t.Fatalf("after second mention: %d", n)
	}
}

func TestChatReactions(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob", "carol")
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	id, token := g["id"].(string), g["share_token"].(string)
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	req(t, app, "POST", "/api/onsave/join/"+token, "carol", `{"name":"Carol","phone":""}`)
	chat := "/api/onsave/groups/" + id + "/messages"
	_, m := req(t, app, "POST", chat, "bob", `{"body":"J'ai payé le tour 1"}`)
	react := "/api/onsave/groups/" + id + "/messages/" + m["id"].(string) + "/reactions"

	// Carol reacts: Bob is told.
	st, r := req(t, app, "PUT", react, "carol", `{"emoji":"❤️","on":true}`)
	if st != 200 || len(r["reactions"].([]any)) != 1 {
		t.Fatalf("react: %d %+v", st, r)
	}
	a := pushes.waitFor(t, "Carol reacted ❤️ to your message in Likelemba ya ba Ndeko")
	if a.Body != "J'ai payé le tour 1" || a.URL != "/onsave/groups/"+id+"/chat" {
		t.Fatalf("reaction alert: %+v", a)
	}
	// Alice adds the same; reactions come back counted, with "mine".
	req(t, app, "PUT", react, "alice", `{"emoji":"❤️","on":true}`)
	req(t, app, "PUT", react, "alice", `{"emoji":"👍","on":true}`)
	_, page := req(t, app, "GET", chat, "alice", "")
	got := page["messages"].([]any)[0].(map[string]any)["reactions"].([]any)
	if len(got) != 2 || got[0].(map[string]any)["emoji"] != "👍" || got[1].(map[string]any)["count"].(float64) != 2 || got[1].(map[string]any)["mine"] != true {
		t.Fatalf("reactions: %+v", got)
	}
	// Reacting again, removing, or reacting to your own message: no alert.
	before := countTitles(pushes, "reacted")
	req(t, app, "PUT", react, "carol", `{"emoji":"❤️","on":true}`)
	req(t, app, "PUT", react, "carol", `{"emoji":"❤️","on":false}`)
	req(t, app, "PUT", react, "bob", `{"emoji":"🎉","on":true}`)
	time.Sleep(200 * time.Millisecond)
	if n := countTitles(pushes, "reacted") - before; n != 0 {
		t.Fatalf("extra alerts: %d", n)
	}
	// Muted authors aren't told; bad emoji and outsiders are refused.
	req(t, app, "PUT", "/api/onsave/groups/"+id+"/chat-mute", "bob", `{"muted":true}`)
	req(t, app, "PUT", react, "carol", `{"emoji":"🙏","on":true}`)
	time.Sleep(200 * time.Millisecond)
	if n := countTitles(pushes, "reacted") - before; n != 0 {
		t.Fatalf("muted author alerted: %d", n)
	}
	if st, _ := req(t, app, "PUT", react, "carol", `{"emoji":"💩","on":true}`); st != 400 {
		t.Fatalf("bad emoji: %d", st)
	}
	if st, _ := req(t, app, "PUT", react, "dave", `{"emoji":"👍","on":true}`); st != 404 {
		t.Fatalf("outsider: %d", st)
	}
}

func TestChatReplies(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob", "carol")
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	id, token := g["id"].(string), g["share_token"].(string)
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	req(t, app, "POST", "/api/onsave/join/"+token, "carol", `{"name":"Carol","phone":""}`)
	chat := "/api/onsave/groups/" + id + "/messages"
	_, orig := req(t, app, "POST", chat, "bob", `{"body":"Qui paie en premier?"}`)
	oid := orig["id"].(string)

	// Bob mutes; Carol replies to him: he's still told, once, as a reply (even if she also mentions him).
	req(t, app, "PUT", "/api/onsave/groups/"+id+"/chat-mute", "bob", `{"muted":true}`)
	st, r := req(t, app, "POST", chat, "carol", `{"body":"@Bob c'est Eddy, tour 1","reply_to":"`+oid+`"}`)
	if st != 201 || r["reply_to"].(map[string]any)["author_name"] != "Bob" || r["reply_to"].(map[string]any)["body"] != "Qui paie en premier?" {
		t.Fatalf("reply: %d %+v", st, r)
	}
	if m := pushes.waitFor(t, "Carol replied to you in Likelemba ya ba Ndeko"); m.Body != "@Bob c'est Eddy, tour 1" {
		t.Fatalf("reply alert: %+v", m)
	}
	time.Sleep(150 * time.Millisecond)
	if countTitles(pushes, "replied to you") != 1 || countTitles(pushes, "mentioned you") != 0 {
		t.Fatalf("alerts: %+v", pushes.all())
	}
	// The list shows the quote; replying to yourself doesn't alert anyone as a reply.
	_, page := req(t, app, "GET", chat, "alice", "")
	msgs := page["messages"].([]any)
	if q := msgs[len(msgs)-1].(map[string]any)["reply_to"]; q == nil || q.(map[string]any)["id"] != oid {
		t.Fatalf("quote in list: %+v", msgs)
	}
	req(t, app, "POST", chat, "bob", `{"body":"Merci","reply_to":"`+oid+`"}`)
	time.Sleep(150 * time.Millisecond)
	if countTitles(pushes, "replied to you") != 1 {
		t.Fatal("self-reply alerted")
	}
	// Replying to a deleted message, or one from another group, is refused.
	_, other := req(t, app, "POST", "/api/money/groups", "carol", `{"owner_name":"Carol","name":"Autre","rules":"","currency":"USD","amount":"5","frequency":"weekly","include_me":true}`)
	_, om := req(t, app, "POST", "/api/onsave/groups/"+other["id"].(string)+"/messages", "carol", `{"body":"ailleurs"}`)
	if st, _ := req(t, app, "POST", chat, "carol", `{"body":"x","reply_to":"`+om["id"].(string)+`"}`); st != 400 {
		t.Fatalf("cross-group reply: %d", st)
	}
	req(t, app, "DELETE", chat+"/"+oid, "bob", "")
	if st, _ := req(t, app, "POST", chat, "carol", `{"body":"x","reply_to":"`+oid+`"}`); st != 400 {
		t.Fatalf("reply to deleted: %d", st)
	}
	// The earlier reply stays, without its quote.
	_, page = req(t, app, "GET", chat, "alice", "")
	for _, x := range page["messages"].([]any) {
		if x.(map[string]any)["id"] == r["id"] && x.(map[string]any)["reply_to"] != nil {
			t.Fatalf("quote of deleted message: %+v", x)
		}
	}
}

func TestChatPins(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob", "carol")
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	id, token := g["id"].(string), g["share_token"].(string)
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	req(t, app, "POST", "/api/onsave/join/"+token, "carol", `{"name":"Carol","phone":""}`)
	chat := "/api/onsave/groups/" + id + "/messages"
	_, m := req(t, app, "POST", chat, "alice", `{"body":"Zelle: eddy@example.com, avant le 1er"}`)
	pin := chat + "/" + m["id"].(string) + "/pin"

	// Members can't pin; the organizer can, and everyone (even muted) is told.
	if st, _ := req(t, app, "PUT", pin, "bob", `{"pinned":true}`); st != 404 {
		t.Fatalf("member pins: %d", st)
	}
	req(t, app, "PUT", "/api/onsave/groups/"+id+"/chat-mute", "carol", `{"muted":true}`)
	if st, _ := req(t, app, "PUT", pin, "alice", `{"pinned":true}`); st != 200 {
		t.Fatalf("pin: %d", st)
	}
	if a := pushes.waitFor(t, "Eddy pinned a message in Likelemba ya ba Ndeko"); a.Body != "📌 Zelle: eddy@example.com, avant le 1er" {
		t.Fatalf("pin alert: %+v", a)
	}
	time.Sleep(150 * time.Millisecond)
	if n := countTitles(pushes, "pinned a message"); n != 2 { // bob and carol
		t.Fatalf("pin alerts: %d", n)
	}
	_, page := req(t, app, "GET", chat, "bob", "")
	if p := page["pinned"].([]any); len(p) != 1 || page["messages"].([]any)[0].(map[string]any)["pinned"] != true {
		t.Fatalf("pinned in page: %+v", page)
	}
	// Pinning again isn't news; at most 3 pinned.
	req(t, app, "PUT", pin, "alice", `{"pinned":true}`)
	for i := 0; i < 3; i++ {
		_, x := req(t, app, "POST", chat, "alice", `{"body":"règle"}`)
		st, _ := req(t, app, "PUT", chat+"/"+x["id"].(string)+"/pin", "alice", `{"pinned":true}`)
		if i < 2 && st != 200 || i == 2 && st != 400 {
			t.Fatalf("pin %d: %d", i, st)
		}
	}
	time.Sleep(150 * time.Millisecond)
	if n := countTitles(pushes, "pinned a message"); n != 6 { // 3 pins × 2 people
		t.Fatalf("pin alerts after more: %d", n)
	}
	// Unpinning frees a slot and sends nothing.
	req(t, app, "PUT", pin, "alice", `{"pinned":false}`)
	if _, page := req(t, app, "GET", chat, "bob", ""); len(page["pinned"].([]any)) != 2 {
		t.Fatalf("after unpin: %+v", page["pinned"])
	}
}
