package identity

import "strings"

// DeviceClass derives mobile, tablet or desktop from a user agent. The raw
// user agent is not stored (doc 09 §5.2); an empty or unknown one is desktop.
// It is a hint for the sessions list, never a security decision.
func DeviceClass(userAgent string) string {
	ua := strings.ToLower(userAgent)
	switch {
	case strings.Contains(ua, "ipad"), strings.Contains(ua, "tablet"):
		return "tablet"
	case strings.Contains(ua, "android") && !strings.Contains(ua, "mobile"):
		return "tablet"
	case strings.Contains(ua, "iphone"), strings.Contains(ua, "ipod"), strings.Contains(ua, "mobi"):
		return "mobile"
	}
	return "desktop"
}
