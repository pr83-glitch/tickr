package power

import (
	"strings"
	"testing"
)

func TestFakeNeverRuns(t *testing.T) {
	var logged []string
	r := Runner{Fake: true, Log: func(s string) { logged = append(logged, s) },
		Exec: func(string, ...string) error { t.Fatal("ran a real command in fake mode"); return nil }}
	for _, a := range All {
		if err := r.Run(a); err != nil {
			t.Fatal(err)
		}
	}
	if len(logged) != len(All) || !strings.Contains(logged[Shutdown], "systemctl --no-block --no-ask-password poweroff") {
		t.Fatal(logged)
	}
}

func TestCommands(t *testing.T) {
	want := map[Action]string{
		Shutdown:  "systemctl --no-block --no-ask-password poweroff",
		Reboot:    "systemctl --no-block --no-ask-password reboot",
		Suspend:   "systemctl --no-block --no-ask-password suspend",
		Hibernate: "systemctl --no-block --no-ask-password hibernate",
	}
	for a, w := range want {
		if got := strings.Join(Command(a), " "); got != w {
			t.Errorf("%v: %q", a, got)
		}
	}
}
