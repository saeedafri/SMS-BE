package compliance

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// CTAWhitelistObject is the registration object that lists the hosts a
// message may link to.
const CTAWhitelistObject = "cta_whitelist"

// LinkHost is the host a link or listed value names, the way both the
// operator and our list compare them: lowercased, without a leading "www.".
// A subdomain is a different host. "" when the value names no host.
func LinkHost(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, " \t\n") {
		return ""
	}
	if !strings.Contains(value, "://") {
		value = "https://" + value
	}
	parsed, err := url.Parse(value)
	if err != nil || !strings.Contains(parsed.Hostname(), ".") {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
}

func isShortener(host string) bool {
	for _, shortener := range shortenerHosts {
		if host == shortener || strings.HasSuffix(host, "."+shortener) {
			return true
		}
	}
	return false
}

var linkPattern = regexp.MustCompile(`(?i)https?://[^\s<>"']+`)

// LinksIn are the links a text carries, trailing punctuation trimmed.
func LinksIn(text string) []string {
	// Every link the pattern matches contains "://" literally, and most SMS
	// carry none: this skips the regexp for them. It ran on every recipient
	// of every campaign page, 1.7% of API CPU at 21k msg/s (rea-findings.md).
	if !strings.Contains(text, "://") {
		return nil
	}
	var out []string
	for _, link := range linkPattern.FindAllString(text, -1) {
		out = append(out, strings.TrimRight(link, ".,;:!?)]}"))
	}
	return out
}

// UnapprovedLink returns the first link in text that the approved hosts do not
// cover, and why, or "" when every link is approved. An empty list refuses
// every link; a text with no link needs no list; a public shortener is
// refused even when listed.
func UnapprovedLink(text string, approved []string) (host, reason string) {
	links := LinksIn(text)
	if len(links) == 0 {
		return "", ""
	}
	// Built only for a text that has a link to judge: parsing every approved
	// entry as a URL, per recipient, cost more than the check itself.
	allowed := make(map[string]bool, len(approved))
	for _, entry := range approved {
		allowed[LinkHost(entry)] = true
	}
	for _, link := range links {
		host := LinkHost(link)
		switch {
		case host == "":
			return link, "Enter a full, valid URL (https://...)."
		case isShortener(host):
			return host, host + " is a URL shortener. URL shorteners are not allowed under DLT. Use the full URL."
		case !allowed[host]:
			return host, fmt.Sprintf("%s is not on your approved links. Add this exact host "+
				"under Compliance, in your DLT account first.", host)
		}
	}
	return "", ""
}
