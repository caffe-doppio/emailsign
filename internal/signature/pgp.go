package signature

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// notice is how long before the end of a key its renewal is suggested.
const notice = 30 * 24 * time.Hour

// Fingerprint asks GnuPG for the one usable secret key matching selector. The
// secret key is required because a signature should only advertise a key its
// owner can actually use. renewal says what to run when that key, or the part
// of it that encrypts or signs, is about to expire. It is empty otherwise.
func Fingerprint(ctx context.Context, selector string) (fingerprint, renewal string, err error) {
	cmd := exec.CommandContext(ctx, "gpg", "--batch", "--with-colons",
		"--fingerprint", "--list-secret-keys", "--", selector)
	out, err := cmd.Output()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return "", "", fmt.Errorf("gpg: %s", strings.TrimSpace(string(exit.Stderr)))
	}
	if err != nil {
		return "", "", err
	}
	return pickKey(string(out), time.Now())
}

// keyPart is a primary key or one of its subkeys.
type keyPart struct {
	fingerprint, state, caps string
	expires                  int64 // Unix time, MaxInt64 for never
}

// pickKey reads GnuPG's colon format, described in its doc/DETAILS file: field
// 2 is the validity, field 7 the expiry, field 10 the fingerprint, field 12 the
// capabilities, where upper-case letters describe the whole key.
func pickKey(colons string, now time.Time) (fingerprint, renewal string, err error) {
	states := map[string]string{
		"i": "invalid", "d": "disabled", "r": "revoked", "e": "expired", "n": "not valid",
	}
	var keys [][]keyPart // the primary key comes first
	for line := range strings.Lines(colons) {
		f := strings.Split(strings.TrimSpace(line), ":")
		switch {
		case (f[0] == "sec" || f[0] == "ssb" && keys != nil) && len(f) > 11:
			part := keyPart{state: states[f[1]], caps: f[11], expires: math.MaxInt64}
			if t, err := strconv.ParseInt(f[6], 10, 64); err == nil {
				part.expires = t
			}
			if f[0] == "ssb" {
				keys[len(keys)-1] = append(keys[len(keys)-1], part)
				break
			}
			if part.state == "" && strings.Contains(part.caps, "D") {
				part.state = "disabled"
			}
			if part.state == "" && !strings.ContainsAny(part.caps, "SE") {
				part.state = "unable to sign or encrypt"
			}
			keys = append(keys, []keyPart{part})
		case f[0] == "fpr" && len(f) > 9 && keys != nil:
			key := keys[len(keys)-1]
			key[len(key)-1].fingerprint = f[9]
		}
	}

	var usable []string
	var refused []error
	for _, key := range keys {
		primary := key[0]
		advice := renew(key, now)
		switch {
		case primary.state == "":
			usable, renewal = append(usable, primary.fingerprint), advice
		case primary.state == "expired" && advice != "":
			refused = append(refused, fmt.Errorf("key %s is expired\n%s", primary.fingerprint, advice))
		default:
			refused = append(refused, fmt.Errorf("key %s is %s", primary.fingerprint, primary.state))
		}
	}
	switch len(usable) {
	case 1:
		return usable[0], renewal, nil
	case 0:
		return "", "", errors.Join(append([]error{errors.New("no usable PGP secret key")}, refused...)...)
	default:
		return "", "", fmt.Errorf("SIG_PGP_KEY matches several usable keys, set it to one fingerprint:\n%s", strings.Join(usable, "\n"))
	}
}

// renew gives the commands that extend a key, or nothing if it has time left.
func renew(key []keyPart, now time.Time) string {
	primary, soon := key[0], now.Add(notice).Unix()
	var reasons, commands []string
	add := func(name string, part keyPart, subkey string) {
		verb := "expires"
		if part.expires <= now.Unix() {
			verb = "expired"
		}
		reasons = append(reasons, fmt.Sprintf("the %s %s on %s", name, verb, time.Unix(part.expires, 0).Format(time.DateOnly)))
		commands = append(commands, "  gpg --quick-set-expire "+primary.fingerprint+" 1y"+subkey)
	}
	if primary.expires < soon {
		add("primary key", primary, "")
	}
	for _, use := range []struct{ letter, name string }{{"e", "encryption subkey"}, {"s", "signing subkey"}} {
		// Only the part that lasts longest matters: it has replaced the others.
		var last keyPart
		for _, part := range key {
			if (part.state == "" || part.state == "expired") && strings.Contains(part.caps, use.letter) && part.expires > last.expires {
				last = part
			}
		}
		// gpg shows a subkey as ending with its primary key at the latest. One
		// that ends at the same time may need nothing.
		if last.fingerprint != "" && last.expires < soon && last.expires < primary.expires {
			// Named, since gpg leaves expired subkeys out of "*".
			add(use.name, last, " "+last.fingerprint)
		}
	}
	if reasons == nil {
		return ""
	}
	return strings.Join(reasons, ", ") + ". To renew for a year:\n" + strings.Join(commands, "\n") +
		"\nThen share your public key again. The fingerprint stays the same."
}
