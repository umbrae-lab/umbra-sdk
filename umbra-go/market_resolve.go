package umbra

import (
	"cmp"
	"context"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// CurrentMarketPlatform is the compilation target of the running host.
const CurrentMarketPlatform = MarketPlatform(runtime.GOOS + "-" + runtime.GOARCH)

func (v MarketVersion) SupportsPlatform(platform MarketPlatform) bool {
	return v.Platforms == nil || (platform.Valid() && slices.Contains(v.Platforms, platform))
}

// MarketHost identifies the host runtime. Engine defaults to the market key.
// MatchEngine can override the default comparator for host-specific syntax.
type MarketHost struct {
	APIVersion      int
	Engine, Version string
	MatchEngine     func(version, constraint string) bool
}

type ResolvedVersion struct {
	Market  string
	ID      string
	Version MarketVersion
	Warning *MarketRevocation
}

type MarketUpdate struct {
	Installed  string
	Revocation *MarketRevocation
	Update     *ResolvedVersion
}

// Parse short versions and optional v prefixes like the market service.
// Compare numeric identifiers as decimal strings to avoid integer overflow.
var semverPattern = regexp.MustCompile(`^v?(0|[1-9][0-9]*)(?:\.(0|[1-9][0-9]*))?(?:\.(0|[1-9][0-9]*))?(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)

type marketSemver struct {
	core [3]string
	pre  []string
}

func numeric(s string) bool { return strings.Trim(s, "0123456789") == "" }

func parseVersion(raw string) *marketSemver {
	m := semverPattern.FindStringSubmatch(raw)
	if m == nil {
		return nil
	}
	v := &marketSemver{}
	for i := range v.core {
		v.core[i] = m[i+1]
		if v.core[i] == "" {
			v.core[i] = "0"
		}
	}
	if m[4] != "" {
		v.pre = strings.Split(m[4], ".")
		for _, id := range v.pre {
			if len(id) > 1 && id[0] == '0' && numeric(id) {
				return nil
			}
		}
	}
	return v
}

func compareID(a, b string) int {
	if numeric(a) != numeric(b) {
		if numeric(a) {
			return -1
		}
		return 1
	}
	if numeric(a) && len(a) != len(b) {
		return cmp.Compare(len(a), len(b))
	}
	return cmp.Compare(a, b)
}

func (v *marketSemver) compare(other *marketSemver) int {
	if n := slices.CompareFunc(v.core[:], other.core[:], compareID); n != 0 {
		return n
	}
	if v.pre == nil || other.pre == nil {
		return cmp.Compare(len(other.pre), len(v.pre))
	}
	return slices.CompareFunc(v.pre, other.pre, compareID)
}

func (v *marketSemver) matches(token string) bool {
	if token == "*" {
		return true
	}
	raw := strings.TrimLeft(token, "<>=^~")
	rhs := parseVersion(raw)
	if rhs == nil {
		return false
	}
	n := v.compare(rhs)
	switch token[:len(token)-len(raw)] {
	case "", "=":
		return n == 0
	case ">":
		return n > 0
	case ">=":
		return n >= 0
	case "<":
		return n < 0
	case "<=":
		return n <= 0
	case "^":
		return n >= 0 && v.core[0] == rhs.core[0]
	case "~":
		return n >= 0 && v.core[0] == rhs.core[0] && v.core[1] == rhs.core[1]
	}
	return false
}

func matchEngine(version, expr string) bool {
	expr = strings.TrimSpace(expr)
	if expr == "" || expr == "*" || strings.EqualFold(version, "dev") {
		return true
	}
	v := parseVersion(version)
	if v == nil {
		return false
	}
	v.pre = nil
	for _, branch := range strings.Split(expr, "||") {
		terms := strings.Fields(branch)
		if len(terms) > 0 && !slices.ContainsFunc(terms, func(term string) bool { return !v.matches(term) }) {
			return true
		}
	}
	return false
}

// Match also works for installations absent from the public catalog.
// A disable rule always takes precedence over a warning.
func (r *MarketRevocations) Match(id, version string) *MarketRevocation {
	actual := parseVersion(version)
	var warning *MarketRevocation
	for i := range r.Items {
		item := &r.Items[i]
		if item.ID != id {
			continue
		}
		for _, raw := range item.Versions {
			v := parseVersion(raw)
			if raw == "*" || (actual != nil && v != nil && actual.compare(v) == 0) {
				if item.Action == "disable" {
					return item
				}
				warning = item
				break
			}
		}
	}
	return warning
}

func (r *MarketRevocations) SelectVersion(id string, versions []MarketVersion, host MarketHost) *ResolvedVersion {
	if host.Engine == "" {
		host.Engine = r.Tenant
	}
	if host.MatchEngine == nil {
		host.MatchEngine = matchEngine
	}
	var best *ResolvedVersion
	var previous *marketSemver
	for _, v := range versions {
		parsed := parseVersion(v.Version)
		if parsed == nil || !v.SupportsPlatform(CurrentMarketPlatform) || v.APIVersion != host.APIVersion || v.APIVersion <= 0 || !host.MatchEngine(host.Version, v.Engines[host.Engine]) {
			continue
		}
		rule := r.Match(id, v.Version)
		if rule != nil && rule.Action == "disable" {
			continue
		}
		if previous == nil || parsed.compare(previous) > 0 {
			previous = parsed
			best = &ResolvedVersion{r.Tenant, id, v, rule}
		}
	}
	return best
}

// ResolveVersion uses the full history for a single plugin.
func (c *PublicMarketClient) ResolveVersion(ctx context.Context, id string, host MarketHost) (*ResolvedVersion, error) {
	detail, err := c.GetPlugin(ctx, id)
	if err != nil {
		return nil, err
	}
	rev, err := c.FetchRevocations(ctx)
	if err != nil {
		return nil, err
	}
	return rev.SelectVersion(id, detail.Versions, host), nil
}

// CheckUpdates reports current revocations even when no update is available.
func (c *PublicMarketClient) CheckUpdates(ctx context.Context, installed map[string]string, host MarketHost) (map[string]MarketUpdate, error) {
	index, err := c.FetchIndex(ctx)
	if err != nil {
		return nil, err
	}
	rev, err := c.FetchRevocations(ctx)
	if err != nil {
		return nil, err
	}
	if rev.Revision != index.Revision {
		return nil, invalidInput("market revisions differ; retry later")
	}
	catalog := make(map[string][]MarketVersion, len(index.Plugins))
	for _, p := range index.Plugins {
		catalog[p.ID] = p.Versions
	}
	out := make(map[string]MarketUpdate, len(installed))
	for id, raw := range installed {
		current := parseVersion(raw)
		versions := catalog[id]
		next := rev.SelectVersion(id, versions, host)
		if next == nil && len(versions) >= 20 {
			detail, err := c.GetPlugin(ctx, id)
			if err != nil {
				return nil, err
			}
			next = rev.SelectVersion(id, detail.Versions, host)
		}
		if current == nil || (next != nil && parseVersion(next.Version.Version).compare(current) <= 0) {
			next = nil
		}
		out[id] = MarketUpdate{raw, rev.Match(id, raw), next}
	}
	return out, nil
}
