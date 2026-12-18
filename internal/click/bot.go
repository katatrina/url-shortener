package click

import (
	"strings"

	agents "github.com/monperrus/crawler-user-agents"
)

// extraBotPatterns covers self-declared bots the crawler list misses.
// Patterns are lowercase and matched as case-insensitive substrings.
var extraBotPatterns = []string{}

// isBot reports whether a click comes from a self-declared bot.
func isBot(isHead bool, userAgent string) bool {
	if isHead {
		return true
	}

	ua := strings.TrimSpace(userAgent)
	if ua == "" {
		return true
	}

	return agents.IsCrawler(ua) || matchesAny(ua, extraBotPatterns)
}

func matchesAny(userAgent string, patterns []string) bool {
	ua := strings.ToLower(userAgent)
	for _, p := range patterns {
		if strings.Contains(ua, p) {
			return true
		}
	}
	return false
}
