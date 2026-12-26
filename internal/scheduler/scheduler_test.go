package scheduler

import (
	"testing"

	"github.com/gangz1o/clash4docker/internal/config"
)

func TestValidateCronAndSync(t *testing.T) {
	valid := []string{"", "0 */6 * * *", "*/15 * * * *", "30 4 * * 0"}
	for _, expr := range valid {
		if err := ValidateCron(expr); err != nil {
			t.Errorf("expected valid cron %q, got error: %v", expr, err)
		}
	}

	invalid := []string{"0 0 * *", "0 * * * * ; rm -rf /", "invalid cron expr", "60 * * * *"}
	for _, expr := range invalid {
		if err := ValidateCron(expr); err == nil {
			t.Errorf("expected error for invalid cron %q", expr)
		}
	}

	s := New()
	s.Start()
	defer s.Stop()

	profiles := []config.Profile{
		{ID: "p1", Type: config.ProfileTypeSubscription, Cron: "0 */6 * * *"},
		{ID: "p2", Type: config.ProfileTypeLocal, Cron: "0 */6 * * *"},
	}
	s.Sync(profiles, "0 3 * * 0", func(string) {}, func() {})
	if got := len(s.cron.Entries()); got != 2 {
		t.Fatalf("expected 2 scheduled entries (1 sub + 1 geodata), got %d", got)
	}

	s.Sync(profiles, "0 3 * * 0", func(string) {}, func() {}, CronJob{Cron: "0 4 * * *", Fn: func() {}})
	if got := len(s.cron.Entries()); got != 3 {
		t.Fatalf("expected 3 scheduled entries (1 sub + 1 geodata + 1 auto-update), got %d", got)
	}

	s.Sync(nil, "", func(string) {}, func() {})
	if got := len(s.cron.Entries()); got != 0 {
		t.Fatalf("expected 0 entries after clearing, got %d", got)
	}
}
