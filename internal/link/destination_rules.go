package link

import (
	"net/netip"
	"net/url"
	"strings"
)

// shortenerDomains are other URL shorteners. Chained short links hide the real destination from checks.
var shortenerDomains = []string{
	"bit.ly", "bitly.com", "tinyurl.com", "t.co", "goo.gl", "ow.ly", "is.gd", "buff.ly",
	"rebrand.ly", "cutt.ly", "shorturl.at", "tiny.cc", "rb.gy", "t.ly", "s.id", "v.gd",
}

// isBlockedDomain reports whether rawURL's host is one of the domains, or a subdomain of one.
func isBlockedDomain(rawURL string, domains []string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	for _, d := range domains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// isInternalHost reports whether rawURL points at localhost, a non-public IP (loopback, private, link-local, ...)
// or a local network name. Such links only reach the visitor's own machine or network, so they have no use on a
// public service.
func isInternalHost(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		addr = addr.Unmap()
		return !addr.IsGlobalUnicast() || addr.IsPrivate()
	}
	// Single-label names ("router", "nas") and .local resolve only inside the visitor's network.
	// With a trailing dot ("example.") the name is a TLD apex instead, which almost never resolves.
	if !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") {
		return true
	}
	// Browsers read hosts like "2130706433" or "0x7f.1" as IPv4 addresses. No real domain ends in a numeric label.
	labels := strings.Split(host, ".")
	return isNumericLabel(labels[len(labels)-1])
}

// hasUserinfo reports whether rawURL carries "user@" or "user:pass@" before the host.
// Such URLs can disguise the real host ("https://google.com@evil.com").
func hasUserinfo(rawURL string) bool {
	u, err := url.Parse(rawURL)
	return err == nil && u.User != nil
}

func isNumericLabel(label string) bool {
	digits := "0123456789"
	if hex, ok := strings.CutPrefix(label, "0x"); ok {
		label, digits = hex, "0123456789abcdef"
		if label == "" {
			return true
		}
	}
	return label != "" && strings.Trim(label, digits) == ""
}
