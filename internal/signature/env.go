// Package signature builds an HTML email signature styled after GitHub's
// repository preview cards.
package signature

import (
	"io"
	"net/url"
	"regexp"

	"github.com/caffe-doppio/emailsign/internal/envfile"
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

// ParseEnv reads the SIG_* values.
func ParseEnv(name string, r io.Reader) (Profile, error) {
	var p Profile
	err := envfile.Read(name, r, []envfile.Field{
		{Key: "SIG_FIRST_NAME", Dst: &p.FirstName, Valid: envfile.NotEmpty, Want: "a name"},
		{Key: "SIG_LAST_NAME", Dst: &p.LastName, Valid: envfile.NotEmpty, Want: "a name"},
		{Key: "SIG_PHONE", Dst: &p.Phone, Valid: phoneRE.MatchString, Want: "an international number, such as +33 6 39 98 12 34"},
		{Key: "SIG_LINKEDIN", Dst: &p.LinkedIn, Valid: linkedInRE.MatchString, Want: "the handle alone, without linkedin.com/in/"},
		{Key: "SIG_GITHUB", Dst: &p.GitHub, Valid: gitHubRE.MatchString, Want: "the handle alone, without @ or github.com/"},
		{Key: "SIG_LOCATION", Dst: &p.Location, Valid: envfile.NotEmpty, Want: "a city"},
		{Key: "SIG_SIRET", Dst: &p.SIRET, Valid: ValidSIRET, Want: "14 digits with a valid checksum"},
		{Key: "SIG_PHOTO_URL", Dst: &p.PhotoURL, Valid: validPhotoURL, Want: "an https:// URL"},
		{Key: "SIG_PGP_KEY", Dst: &p.PGPKey, Valid: envfile.NotEmpty, Want: "a fingerprint, key ID or email address"},
	})
	return p, err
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
