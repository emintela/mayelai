package routes

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, 0, color.RGBA{200, 30, 60, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func postPhoto(t *testing.T, app *fiber.App, path, user, caption string, photo []byte) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("body", caption)
	fw, _ := mw.CreateFormFile("photo", "p.png")
	_, _ = fw.Write(photo)
	mw.Close()
	rq := httptest.NewRequest("POST", path, &buf)
	rq.Header.Set("Content-Type", mw.FormDataContentType())
	rq.Header.Set("X-Test-User", user)
	resp, err := app.Test(rq, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func getRaw(t *testing.T, app *fiber.App, path, user string) (int, string, []byte) {
	t.Helper()
	rq := httptest.NewRequest("GET", path, nil)
	rq.Header.Set("X-Test-User", user)
	resp, err := app.Test(rq, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), raw
}

func TestChatPhotos(t *testing.T) {
	app, _, _, pushes := moneyAppWithPush(t, 0, 0)
	subscribeAll(t, app, "alice", "bob")
	_, g := req(t, app, "POST", "/api/money/groups", "alice", newGroup)
	id, token := g["id"].(string), g["share_token"].(string)
	req(t, app, "POST", "/api/onsave/join/"+token, "bob", `{"name":"Bob","phone":""}`)
	chat := "/api/onsave/groups/" + id + "/messages"

	// Bob sends a PNG without a caption: it's stored as JPEG with its size.
	st, m := postPhoto(t, app, chat, "bob", "", pngBytes(t, 640, 480))
	if st != 201 || m["body"] != "" || m["photo"].(map[string]any)["width"].(float64) != 640 {
		t.Fatalf("photo: %d %+v", st, m)
	}
	mid := m["id"].(string)
	if a := pushes.waitFor(t, "Likelemba ya ba Ndeko"); a.Body != "Bob: 📷 Photo" && !strings.HasPrefix(a.Title, "Bob joined") {
		t.Fatalf("photo alert: %+v", a)
	}
	var found bool
	for i := 0; i < 50 && !found; i++ {
		for _, x := range pushes.all() {
			found = found || x.Body == "Bob: 📷 Photo"
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !found {
		t.Fatalf("no photo alert: %+v", pushes.all())
	}

	// Alice (in the group) loads it as a JPEG; Dave can't.
	st, ct, raw := getRaw(t, app, chat+"/"+mid+"/photo", "alice")
	if st != 200 || ct != "image/jpeg" {
		t.Fatalf("load: %d %s", st, ct)
	}
	if _, err := jpeg.Decode(bytes.NewReader(raw)); err != nil {
		t.Fatalf("not a jpeg: %v", err)
	}
	if st, _, _ := getRaw(t, app, chat+"/"+mid+"/photo", "dave"); st != 404 {
		t.Fatalf("dave loads: %d", st)
	}
	_, page := req(t, app, "GET", chat, "alice", "")
	if p := page["messages"].([]any)[0].(map[string]any)["photo"]; p == nil {
		t.Fatalf("photo missing in list: %+v", page)
	}

	// A caption with a mention; junk and huge images are refused.
	if st, out := postPhoto(t, app, chat, "bob", "Le reçu @Eddy", pngBytes(t, 100, 100)); st != 201 || out["body"] != "Le reçu @Eddy" {
		t.Fatalf("caption: %d %+v", st, out)
	}
	pushes.waitFor(t, "Bob mentioned you in")
	if st, _ := postPhoto(t, app, chat, "bob", "", []byte("not an image")); st != 400 {
		t.Fatalf("junk: %d", st)
	}
	if st, _ := postPhoto(t, app, chat, "bob", "", pngBytes(t, 5000, 2)); st != 400 {
		t.Fatalf("too wide: %d", st)
	}
	if st, _ := postPhoto(t, app, chat, "dave", "", pngBytes(t, 10, 10)); st != 404 {
		t.Fatalf("dave posts: %d", st)
	}

	// Deleting the message removes the photo.
	req(t, app, "DELETE", chat+"/"+mid, "bob", "")
	if st, _, _ := getRaw(t, app, chat+"/"+mid+"/photo", "alice"); st != 404 {
		t.Fatalf("photo after delete: %d", st)
	}
}
