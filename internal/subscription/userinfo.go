package subscription

import (
	"math"
	"strconv"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
)

// ParseUserInfo parses Mihomo/Clash standard `Subscription-Userinfo` header,
// e.g. `upload=1024; download=2048; total=1.07e+12; expire=1735689600`.
func ParseUserInfo(header string) *config.SubscriptionUserInfo {
	if strings.TrimSpace(header) == "" {
		return nil
	}
	info := &config.SubscriptionUserInfo{}
	matched := false
	for _, part := range strings.Split(header, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(kv[0]))
		val, ok := parseFlexibleInt64(kv[1])
		if !ok {
			continue
		}
		switch key {
		case "upload":
			info.Upload = val
			matched = true
		case "download":
			info.Download = val
			matched = true
		case "total":
			info.Total = val
			matched = true
		case "expire":
			info.Expire = val
			matched = true
		}
	}
	if !matched {
		return nil
	}
	return info
}

func parseFlexibleInt64(raw string) (int64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return v, true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return int64(math.Round(f)), true
	}
	return 0, false
}
