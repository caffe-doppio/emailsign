// Package signature builds an HTML email signature styled after GitHub's
// repository preview cards.
package signature

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"
)

// Profile holds the values that do not change from one application to the next.
type Profile struct {
	FirstName, LastName, Phone, LinkedIn, GitHub, Location, SIRET, PhotoURL, PGPKey string
}

var (
	phoneRE    = regexp.MustCompile(`^\+[1-9](?:[ .-]?\d){7,14}$`)
	linkedInRE = regexp.MustCompile(`^[\p{L}\p{N}-]+$`)
	gitHubRE   = regexp.MustCompile(`^[A-Za-z0-9-]{1,39}$`)
)

// ParseEnv reads a KEY=value file. It is strict: unknown, repeated, missing or
// malformed keys are errors. Messages never quote a value, which is personal.
func ParseEnv(name string, r io.Reader) (Profile, error) {
	var p Profile
	notEmpty := func(s string) bool { return s != "" }
	type field struct {
		dst   *string
		valid func(string) bool
		want  string
	}
	keys := []string{
		"SIG_FIRST_NAME", "SIG_LAST_NAME", "SIG_PHONE", "SIG_LINKEDIN",
		"SIG_GITHUB", "SIG_LOCATION", "SIG_SIRET", "SIG_PHOTO_URL", "SIG_PGP_KEY",
	}
	fields := map[string]field{
		"SIG_FIRST_NAME": {&p.FirstName, notEmpty, "a name"},
		"SIG_LAST_NAME":  {&p.LastName, notEmpty, "a name"},
		"SIG_PHONE":      {&p.Phone, phoneRE.MatchString, "an international number, such as +33 6 39 98 12 34"},
		"SIG_LINKEDIN":   {&p.LinkedIn, linkedInRE.MatchString, "the handle alone, without linkedin.com/in/"},
		"SIG_GITHUB":     {&p.GitHub, gitHubRE.MatchString, "the handle alone, without @ or github.com/"},
		"SIG_LOCATION":   {&p.Location, notEmpty, "a city"},
		"SIG_SIRET":      {&p.SIRET, ValidSIRET, "14 digits with a valid checksum"},
		"SIG_PHOTO_URL":  {&p.PhotoURL, validPhotoURL, "an https:// URL"},
		"SIG_PGP_KEY":    {&p.PGPKey, notEmpty, "a fingerprint, key ID or email address"},
	}

	seen := map[string]bool{}
	scanner := bufio.NewScanner(r)
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return Profile{}, fmt.Errorf("%s:%d: want KEY=value", name, n)
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if len(value) > 1 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		f, known := fields[key]
		if !known {
			return Profile{}, fmt.Errorf("%s:%d: unknown key %s", name, n, key)
		}
		if seen[key] {
			return Profile{}, fmt.Errorf("%s:%d: %s is set twice", name, n, key)
		}
		seen[key] = true
		if !f.valid(value) {
			return Profile{}, fmt.Errorf("%s:%d: %s: want %s", name, n, key, f.want)
		}
		*f.dst = value
	}
	if err := scanner.Err(); err != nil {
		return Profile{}, fmt.Errorf("%s: %w", name, err)
	}

	var missing []error
	for _, key := range keys {
		if !seen[key] {
			missing = append(missing, fmt.Errorf("%s: %s is missing", name, key))
		}
	}
	if err := errors.Join(missing...); err != nil {
		return Profile{}, err
	}
	return p, nil
}

// ValidSIRET checks the length and the Luhn checksum of a SIRET.
//
// ponytail: La Poste establishments (SIREN 356000000) follow another checksum
// and are refused; add the exception if one of them ever needs a signature.
func ValidSIRET(s string) bool {
	if len(s) != 14 {
		return false
	}
	sum := 0
	for i, c := range s {
		if c < '0' || c > '9' {
			return false
		}
		d := int(c - '0')
		if i%2 == 0 { // 14 digits: the doubled positions are the even indexes
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return sum%10 == 0
}

func validPhotoURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != ""
}
