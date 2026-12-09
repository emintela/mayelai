package money

import "testing"

func TestMentions(t *testing.T) {
	cases := []struct {
		body, name string
		want       bool
	}{
		{"@Bob tu as payé?", "Bob", true},
		{"merci @bob!", "Bob", true},
		{"merci @Bobby", "Bob", false},
		{"email bob@bob.com", "Bob", false},
		{"@Mama Nzinga on attend", "Mama Nzinga", true},
		{"@Mama on attend", "Mama Nzinga", false},
		{"@Aimée merci", "Aimée", true},
		{"pas de mention", "Bob", false},
	}
	for _, c := range cases {
		if got := mentions(c.body, c.name); got != c.want {
			t.Errorf("mentions(%q, %q) = %v", c.body, c.name, got)
		}
	}
}
