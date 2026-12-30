// Package thunderbird installs a signature in the Thunderbird profile of this
// computer: a copy of the file, and the settings that point to it in prefs.js.
package thunderbird

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ErrOpen means that Thunderbird is running. It keeps its settings in memory
// and writes them all over prefs.js when it quits.
var ErrOpen = errors.New("Thunderbird is open")

// folder is where the copies live, inside the profile.
const folder = "emailsign"

// Profile is the path of a profile directory.
type Profile string

// Find returns the profile Thunderbird opens by default.
//
// ponytail: macOS and Linux packages only. Flatpak, Snap and Windows keep the
// profile elsewhere, add their directory here once someone can test it.
func Find() (Profile, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	var looked []string
	for _, root := range []string{
		filepath.Join(home, "Library", "Thunderbird"),
		filepath.Join(home, ".thunderbird"),
	} {
		path := filepath.Join(root, "profiles.ini")
		ini, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			looked = append(looked, path)
			continue
		}
		if err != nil {
			return "", err
		}
		dir, err := defaultProfile(string(ini))
		if err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(root, filepath.FromSlash(dir))
		}
		return Profile(dir), nil
	}
	return "", fmt.Errorf("no Thunderbird profile, looked for %s", strings.Join(looked, " and "))
}

// defaultProfile reads profiles.ini. An [Install…] section names the profile of
// one copy of Thunderbird. It wins over the Default=1 of a [Profile…] section,
// a leftover from versions before 68.
func defaultProfile(ini string) (string, error) {
	var installed []string
	var section, path, older string
	for line := range strings.Lines(ini) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section, path = line, ""
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		switch {
		case strings.HasPrefix(section, "[Install") && key == "Default":
			if !slices.Contains(installed, value) {
				installed = append(installed, value)
			}
		case strings.HasPrefix(section, "[Profile") && key == "Path":
			path = value
		case strings.HasPrefix(section, "[Profile") && key == "Default" && value == "1":
			older = path
		}
	}
	switch {
	case len(installed) == 1:
		return installed[0], nil
	case len(installed) > 1:
		return "", fmt.Errorf("several copies of Thunderbird, each with its profile: %s", strings.Join(installed, ", "))
	case older != "":
		return older, nil
	}
	return "", errors.New("no default profile")
}

// Copy writes the signature into the profile and returns its path. Thunderbird
// reads the file for each new message, so this works while it is open.
func (p Profile) Copy(name string, html []byte) (string, error) {
	path := p.path(name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, html, 0o600)
}

func (p Profile) path(name string) string { return filepath.Join(string(p), folder, name) }

// Identity is one sender address.
type Identity struct {
	ID, Email string
	File      string // name of the signature file in use, if any
	Installed bool   // that file is the one asked about
}

var prefRE = regexp.MustCompile(`(?m)^user_pref\("mail\.identity\.(id\d+)\.([^"]+)", (.*)\);\r?$`)

// Identities lists the sender addresses, and whether they use the file name.
func (p Profile) Identities(name string) ([]Identity, error) {
	prefs, err := os.ReadFile(p.prefs())
	if err != nil {
		return nil, err
	}
	values := map[string]map[string]string{}
	var ids []string // in file order
	for _, m := range prefRE.FindAllStringSubmatch(string(prefs), -1) {
		if values[m[1]] == nil {
			values[m[1]] = map[string]string{}
			ids = append(ids, m[1])
		}
		values[m[1]][m[2]] = m[3]
	}
	var found []Identity
	for _, id := range ids {
		set := values[id]
		email, err := strconv.Unquote(set["useremail"])
		if err != nil || email == "" {
			continue
		}
		identity := Identity{ID: id, Email: email, Installed: true}
		if file, err := strconv.Unquote(set["sig_file"]); err == nil && set["attach_signature"] == "true" {
			identity.File = filepath.Base(file)
		}
		for _, s := range p.settings(name) {
			identity.Installed = identity.Installed && set[s.key] == s.value
		}
		found = append(found, identity)
	}
	if found == nil {
		return nil, fmt.Errorf("%s: no email account", p.prefs())
	}
	return found, nil
}

type setting struct{ key, value string }

// settings is what attaches the file. Thunderbird reads the path relative to
// the profile first, and the absolute one only without it: both must change.
func (p Profile) settings(name string) []setting {
	quote := func(s string) string { return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"` }
	return []setting{
		{"attach_signature", "true"},
		{"sig_file", quote(p.path(name))},
		{"sig_file-rel", quote("[ProfD]" + folder + "/" + name)},
	}
}

func (p Profile) prefs() string { return filepath.Join(string(p), "prefs.js") }

// Use attaches the copied file to these identities, or returns ErrOpen. The
// previous settings stay next to prefs.js, which holds every mail account.
func (p Profile) Use(name string, ids []string) error {
	release, err := lock(string(p)) // also keeps Thunderbird from starting meanwhile
	if err != nil {
		return err
	}
	defer release()
	before, err := os.ReadFile(p.prefs())
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimRight(string(before), "\r\n"), "\n")
	for _, id := range ids {
		for _, s := range p.settings(name) {
			start := `user_pref("mail.identity.` + id + "." + s.key + `", `
			lines = slices.DeleteFunc(lines, func(l string) bool { return strings.HasPrefix(l, start) })
			lines = append(lines, start+s.value+");")
		}
	}
	after := []byte(strings.Join(lines, "\n") + "\n")
	if bytes.Equal(before, after) {
		return nil
	}
	if err := os.WriteFile(p.prefs()+".before-emailsign", before, 0o600); err != nil {
		return err
	}
	return replace(p.prefs(), after)
}

// replace swaps the file in one step: a full disk or a crash leaves the old one.
func replace(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "prefs-*.js")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // fails after the rename, as it should
	_, err = f.Write(data)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
