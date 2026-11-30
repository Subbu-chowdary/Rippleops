package agentclient

import "testing"

func TestGraphIDFromStoreKey(t *testing.T) {
	for key, want := range map[string]string{
		"org-a":                 "default",
		"org-a--g0123456789ab":  "g0123456789ab",
		"org--x--g0123456789ab": "g0123456789ab",
		"org-a--nonsense":       "default",
		"":                      "default",
	} {
		if got := GraphIDFromStoreKey(key); got != want {
			t.Errorf("%q -> %q, want %q", key, got, want)
		}
	}
}

func TestOutcome(t *testing.T) {
	cases := []struct {
		refused, blocked, needs bool
		intent                  string
		failed                  bool
		want                    string
	}{
		{false, false, false, "search_knowledge", false, "answered"},
		{true, false, false, "propose_work_order", false, "refused"},
		{false, true, false, "confirm_action", false, "blocked"},
		{false, false, true, "propose_work_order", false, "needs_confirm"},
		{false, false, false, "confirm_action", false, "confirmed"},
		{true, false, false, "search_knowledge", true, "error"},
	}
	for _, c := range cases {
		if got := Outcome(c.refused, c.blocked, c.needs, c.intent, c.failed); got != c.want {
			t.Errorf("%+v -> %s", c, got)
		}
	}
}
