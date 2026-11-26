package push

import "testing"

func TestKnownPushService(t *testing.T) {
	s := &Service{}
	for endpoint, want := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/abc":           true,
		"https://web.push.apple.com/QGx":                    true,
		"https://updates.push.services.mozilla.com/wpush/x": true,
		"https://wns2-par02p.notify.windows.com/w/?token=x": true,
		"https://mayelai.internal/admin":                    false,
		"https://googleapis.com.evil.example/x":             false,
		"http://fcm.googleapis.com/x":                       false,
		"https://fcm.googleapis.com:8443/x":                 false,
		"https://user@fcm.googleapis.com/x":                 false,
		"not a url":                                         false,
	} {
		if got := s.knownPushService(endpoint); got != want {
			t.Errorf("%s: got %v, want %v", endpoint, got, want)
		}
	}
	s.anyPushHost = true
	if !s.knownPushService("https://push.example/x") || s.knownPushService("http://push.example/x") {
		t.Error("test mode should accept any https address only")
	}
}
