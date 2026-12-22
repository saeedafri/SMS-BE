package messaging

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/saeedafri/sms-be/internal/domain/audience"
)

// Template binding, the specifically Indian gate.
//
// An Indian operator does not read a message and decide whether it looks like
// spam. It matches the content against a template registered on DLT and drops
// everything that does not match. So "the body must be a legal instantiation of
// the registered template" is not a style rule — it is the difference between a
// message that arrives and one that is dropped after we charged for it.
//
// A legal instantiation means: take the registered body, treat every {{name}}
// as a wildcard of at most dltVariableMax characters, and require the
// submitted text to carry the remaining fixed segments, in order, anchored at
// both ends.
//
// Anchored is the whole point. A substring check passes for a message that
// merely opens with the template's first words and then says something else
// entirely, which is a different message and is exactly what the operator will
// drop.
func MatchesTemplate(templateBody, submitted string) bool {
	matcher := templatePattern(templateBody)
	// A campaign page renders the same text for many recipients, and the
	// gate checks each one: the same (template, text) pair gives the same
	// answer, so the last one is remembered per template. A personalised
	// text misses and runs the regexp, as before. MatchString was 1.7% of
	// API CPU at 21k msg/s (rea-findings.md).
	if last := matcher.last.Load(); last != nil && last.text == submitted {
		return last.matches
	}
	matches := matcher.re.MatchString(submitted)
	matcher.last.Store(&templateVerdict{text: submitted, matches: matches})
	return matches
}

// templateMatcher is a template's compiled pattern and its latest verdict.
type templateMatcher struct {
	re   *regexp.Regexp
	last atomic.Pointer[templateVerdict]
}

type templateVerdict struct {
	text    string
	matches bool
}

// dltVariableMax is the most characters DLT takes in one variable value. A
// longer value is dropped at scrubbing (VIDEOCON 5312, DLT 635), so it is not
// an instantiation of the template.
const dltVariableMax = 30

// ponytail: one compiled pattern per distinct template body, never evicted;
// bounded by the platform's template count. Add an LRU if that ever grows large.
var templatePatterns sync.Map

// templatePattern is the template as an anchored expression: its fixed text
// literally, each variable as up to dltVariableMax characters of anything.
// RE2 tries every split, so a fixed segment that also appears inside a value
// cannot push the wrong span over the limit.
//
// A link slot is exempt: DLT registers a link as its own variable type
// ({#url#}) rather than {#var#}, and our tracked {{link}} is longer than 30
// characters. ponytail: a link slot is known by its name ({{link}}, {{url}},
// {{track_url}}) until templates record each variable's DLT type.
func templatePattern(body string) *templateMatcher {
	if cached, ok := templatePatterns.Load(body); ok {
		return cached.(*templateMatcher)
	}
	var pattern strings.Builder
	pattern.WriteString(`\A`)
	remainder := body
	for {
		open := strings.Index(remainder, "{{")
		close := -1
		if open >= 0 {
			close = strings.Index(remainder[open:], "}}")
		}
		// An unclosed {{ is literal text, because it is: the customer wrote
		// it, the regulator approved it, and guessing that they meant a
		// variable would silently widen what the template matches.
		if close < 0 {
			pattern.WriteString(regexp.QuoteMeta(remainder))
			break
		}
		pattern.WriteString(regexp.QuoteMeta(remainder[:open]))
		if IsLinkSlot(remainder[open+2 : open+close]) {
			pattern.WriteString(`(?s:.*)`)
		} else {
			fmt.Fprintf(&pattern, `(?s:.{0,%d})`, dltVariableMax)
		}
		remainder = remainder[open+close+len("}}"):]
	}
	pattern.WriteString(`\z`)
	compiled := &templateMatcher{re: regexp.MustCompile(pattern.String())}
	actual, _ := templatePatterns.LoadOrStore(body, compiled)
	return actual.(*templateMatcher)
}

// IsLinkSlot reports whether a template variable carries a link: {{link}},
// {{url}}, {{track_url}} and the like. A link is exempt from the 30-character
// variable limits, DLT's and Airtel's, because each registers it as its own
// type ({#url#}; actionUrlVariables) and a tracked link is longer than 30.
func IsLinkSlot(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return strings.Contains(name, audience.LinkSlot) || strings.Contains(name, "url")
}
