package signature

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"strings"
	"unicode"
)

//go:embed signature.html.tmpl
var cardHTML string

var card = template.Must(template.New("signature").Parse(cardHTML))

// Card is everything a signature shows.
type Card struct {
	Profile
	Fingerprint string
	Job         string
	Scope       []string
	Stack       []Share
}

// Tel is the phone number without separators, for a tel: link.
func (c Card) Tel() string {
	return strings.NewReplacer(" ", "", ".", "", "-", "").Replace(c.Phone)
}

// GroupedSIRET is the SIRET in its usual 3-3-3-5 grouping.
func (c Card) GroupedSIRET() string {
	s := c.SIRET
	return s[:3] + " " + s[3:6] + " " + s[6:9] + " " + s[9:]
}

// StackLabel describes the bar for screen readers.
func (c Card) StackLabel() string {
	var parts []string
	for _, s := range c.Stack {
		parts = append(parts, fmt.Sprintf("%s %d%%", s.Name, s.Percent))
	}
	return strings.Join(parts, ", ")
}

// Render returns the signature as an HTML table in plain ASCII. The file has no
// <head> to declare a charset, so accents are written as character references
// and survive any browser or mail client guess.
func Render(c Card) ([]byte, error) {
	var html, ascii bytes.Buffer
	if err := card.Execute(&html, c); err != nil {
		return nil, err
	}
	for _, r := range html.String() {
		if r > unicode.MaxASCII {
			fmt.Fprintf(&ascii, "&#%d;", r)
		} else {
			ascii.WriteRune(r)
		}
	}
	return ascii.Bytes(), nil
}

// Filename returns firstname_job.html. Only letters and digits are kept, so a
// job title such as "UI/UX" cannot point at another directory.
func Filename(firstName, job string) (string, error) {
	first, title := slug(firstName), slug(job)
	if first == "" || title == "" {
		return "", errors.New("the first name and the job title need at least one letter or digit")
	}
	return first + "_" + title + ".html", nil
}

func slug(s string) string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	return strings.Join(words, "-")
}
