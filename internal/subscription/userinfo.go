package subscription

import (
	"strconv"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
)

// ParseUserInfo parses Mihomo/Clash standard `Subscription-Userinfo` header,
// e.g. `upload=1024; download=2048; total=1048576; expire=1735689600`.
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
		val, err := strconv.ParseInt(strings.TrimSpace(kv[1]), 10, 64)
		if err != nil {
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
