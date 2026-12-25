package subscription

import (
	"testing"

	"github.com/gangz1o/clash4docker/internal/scheduler"
)

func TestParseUserInfo(t *testing.T) {
	info := ParseUserInfo("upload=1024; download=2048; total=1048576; expire=1767225600")
	if info == nil {
		t.Fatal("expected parsed user info")
	}
	if info.Upload != 1024 || info.Download != 2048 || info.Total != 1048576 || info.Expire != 1767225600 {
		t.Fatalf("unexpected userinfo: %+v", info)
	}
	if ParseUserInfo("garbage") != nil {
		t.Fatal("expected nil for invalid header")
	}
}

func TestValidateCron(t *testing.T) {
	if err := scheduler.ValidateCron("0 */6 * * *"); err != nil {
		t.Fatalf("valid cron rejected: %v", err)
	}
	if err := scheduler.ValidateCron("0 * * * *;touch /tmp/pwn"); err == nil {
		t.Fatal("expected injection cron to fail")
	}
	if err := scheduler.ValidateCron("* * *"); err == nil {
		t.Fatal("expected 3-field cron to fail")
	}
}
