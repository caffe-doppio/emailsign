package signature

import (
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

//go:embed colors.css
var defaultCSS string

// Tech is a technology name, as displayed, and its colour.
type Tech struct{ Name, Color string }

// Share is the part of the stack bar taken by one technology.
type Share struct {
	Tech
	Percent int
}

// Palette maps a lower-case technology name, or a synonym, to its Tech.
type Palette map[string]Tech

var (
	ruleRE  = regexp.MustCompile(`(\[data-lang="[^"]+"\](?:\s*,\s*\[data-lang="[^"]+"\])*)\s*\{\s*background-color:\s*(#[0-9A-Fa-f]{6});?\s*\}`)
	nameRE  = regexp.MustCompile(`"([^"]+)"`)
	shareRE = regexp.MustCompile(`^(.+?)\s+(\d{1,3})\s*%?$`)
)

// DefaultPalette returns the embedded GitHub colours.
func DefaultPalette() (Palette, error) {
	p := Palette{}
	return p, p.Add(defaultCSS)
}

// Add reads colour rules from a stylesheet. The first name of a rule is the one
// displayed, the others are synonyms. Later rules win. A rule in any other form
// is an error, so that a typo cannot be silently skipped.
func (p Palette) Add(css string) error {
	rules := ruleRE.FindAllStringSubmatch(css, -1)
	if len(rules) != strings.Count(css, "{") {
		return errors.New(`every rule must read [data-lang="Name"] { background-color: #rrggbb; }`)
	}
	for _, r := range rules {
		names := nameRE.FindAllStringSubmatch(r[1], -1)
		tech := Tech{Name: names[0][1], Color: r[2]}
		// A new colour for a known technology also applies to its synonyms.
		if old, ok := p[strings.ToLower(tech.Name)]; ok && strings.EqualFold(old.Name, tech.Name) {
			for key, t := range p {
				if t == old {
					p[key] = tech
				}
			}
		}
		for _, n := range names {
			p[strings.ToLower(n[1])] = tech
		}
	}
	return nil
}

// ParseStack reads "Go 45, Python 30, Shell 25" and sorts it by share, largest
// first, as GitHub does.
func ParseStack(input string, palette Palette) ([]Share, error) {
	var shares []Share
	total := 0
	for part := range strings.SplitSeq(input, ",") {
		m := shareRE.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			return nil, fmt.Errorf("cannot read %q: want a name and a whole percentage, such as Go 45", strings.TrimSpace(part))
		}
		tech, ok := palette[strings.ToLower(m[1])]
		if !ok {
			return nil, fmt.Errorf("no colour for %q", m[1])
		}
		percent, err := strconv.Atoi(m[2])
		if err != nil {
			return nil, err
		}
		if percent == 0 {
			return nil, fmt.Errorf("%s is at 0%%: leave it out", tech.Name)
		}
		if slices.ContainsFunc(shares, func(s Share) bool { return s.Tech == tech }) {
			return nil, fmt.Errorf("%s is listed twice", tech.Name)
		}
		shares = append(shares, Share{tech, percent})
		total += percent
	}
	if total != 100 {
		return nil, &TotalError{total, scale(shares, total)}
	}
	sortShares(shares)
	return shares, nil
}

func sortShares(shares []Share) {
	slices.SortStableFunc(shares, func(a, b Share) int { return b.Percent - a.Percent })
}

// TotalError is a stack that is right but for its total.
type TotalError struct {
	Total  int
	Scaled []Share // same proportions at 100%, nil when a share would fall to 0%
}

func (e *TotalError) Error() string {
	return fmt.Sprintf("the total is %d%%, it must be 100%%", e.Total)
}

// scale brings the total to 100. The points lost to rounding go to the shares
// that lost the most.
func scale(shares []Share, total int) []Share {
	scaled := slices.Clone(shares)
	missing := 100
	for i := range scaled {
		scaled[i].Percent = shares[i].Percent * 100 / total
		missing -= scaled[i].Percent
	}
	order := make([]int, len(shares))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return shares[b].Percent*100%total - shares[a].Percent*100%total
	})
	for _, i := range order[:missing] { // each share lost less than one point
		scaled[i].Percent++
	}
	if slices.ContainsFunc(scaled, func(s Share) bool { return s.Percent == 0 }) {
		return nil
	}
	sortShares(scaled)
	return scaled
}
