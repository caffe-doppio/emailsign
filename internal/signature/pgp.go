package signature

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Fingerprint asks GnuPG for the one usable secret key matching selector. The
// secret key is required because a signature should only advertise a key its
// owner can actually use.
func Fingerprint(ctx context.Context, selector string) (string, error) {
	cmd := exec.CommandContext(ctx, "gpg", "--batch", "--with-colons",
		"--fingerprint", "--list-secret-keys", "--", selector)
	out, err := cmd.Output()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return "", fmt.Errorf("gpg: %s", strings.TrimSpace(string(exit.Stderr)))
	}
	if err != nil {
		return "", err
	}
	return pickKey(string(out))
}

// pickKey reads GnuPG's colon format, described in its doc/DETAILS file: field
// 2 is the validity, field 10 the fingerprint, field 12 the capabilities, where
// upper-case letters describe the whole key.
func pickKey(colons string) (string, error) {
	states := map[string]string{
		"i": "invalid", "d": "disabled", "r": "revoked", "e": "expired", "n": "not valid",
	}
	var usable []string
	var refused []error
	state, wantFpr := "", false
	for line := range strings.Lines(colons) {
		f := strings.Split(strings.TrimSpace(line), ":")
		switch {
		case f[0] == "sec" && len(f) > 11:
			state, wantFpr = states[f[1]], true
			if state == "" && strings.Contains(f[11], "D") {
				state = "disabled"
			}
			if state == "" && !strings.ContainsAny(f[11], "SE") {
				state = "unable to sign or encrypt"
			}
		case f[0] == "fpr" && len(f) > 9 && wantFpr: // later fpr lines belong to subkeys
			wantFpr = false
			if state == "" {
				usable = append(usable, f[9])
			} else {
				refused = append(refused, fmt.Errorf("key %s is %s", f[9], state))
			}
		}
	}
	switch len(usable) {
	case 1:
		return usable[0], nil
	case 0:
		return "", errors.Join(append([]error{errors.New("no usable PGP secret key")}, refused...)...)
	default:
		return "", fmt.Errorf("SIG_PGP_KEY matches several usable keys, set it to one fingerprint:\n%s", strings.Join(usable, "\n"))
	}
}
