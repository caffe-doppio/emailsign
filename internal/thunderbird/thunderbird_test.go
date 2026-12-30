//go:build unix

package thunderbird

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const prefs = `// Mozilla User Preferences

user_pref("mail.identity.id1.attach_signature", true);
user_pref("mail.identity.id1.sig_file", "/old/mine.html");
user_pref("mail.identity.id1.sig_file-rel", "[ProfD]../../old/mine.html");
user_pref("mail.identity.id1.useremail", "ada@example.org");
user_pref("mail.identity.id2.fullName", "Ada \"Countess\"");
user_pref("mail.identity.id2.useremail", "countess@example.org");
user_pref("mail.server.server1.type", "imap");
`

func profile(t *testing.T) Profile {
	t.Helper()
	p := Profile(filepath.Join(t.TempDir(), `a "b" \c`))
	if err := os.Mkdir(string(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.prefs(), []byte(prefs), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestUse(t *testing.T) {
	p := profile(t)
	path, err := p.Copy("ada.html", []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "hello" {
		t.Errorf("copy: %q", got)
	}
	before, err := p.Identities("ada.html")
	if err != nil || len(before) != 2 || before[0] != (Identity{"id1", "ada@example.org", "mine.html", false}) || before[1] != (Identity{"id2", "countess@example.org", "", false}) {
		t.Fatalf("before: %+v, %v", before, err)
	}

	if err := p.Use("ada.html", []string{"id1"}); err != nil {
		t.Fatal(err)
	}
	after, err := p.Identities("ada.html")
	if err != nil || len(after) != 2 {
		t.Fatalf("after: %+v, %v", after, err)
	}
	for _, got := range after {
		if got.Installed != (got.ID == "id1") {
			t.Errorf("after: %+v", got)
		}
	}
	data, _ := os.ReadFile(p.prefs())
	for _, want := range []string{
		`user_pref("mail.identity.id1.sig_file-rel", "[ProfD]emailsign/ada.html");` + "\n",
		`a \"b\" \\c/emailsign/ada.html");` + "\n",
		`"Ada \"Countess\""`, `"mail.server.server1.type", "imap"`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("no %s in:\n%s", want, data)
		}
	}
	if strings.Contains(string(data), "mine.html") || strings.Count(string(data), ".sig_file\"") != 1 {
		t.Errorf("the old path is still there:\n%s", data)
	}
	if kept, _ := os.ReadFile(p.prefs() + ".before-emailsign"); string(kept) != prefs {
		t.Errorf("previous settings: %q", kept)
	}
}

// TestOpen holds the lock from another process, as Thunderbird does: a process
// is never refused its own lock.
func TestOpen(t *testing.T) {
	if dir := os.Getenv("HOLD_LOCK"); dir != "" {
		if _, err := lock(dir); err != nil {
			t.Fatal(err)
		}
		os.Stdout.WriteString("locked\n")
		bufio.NewReader(os.Stdin).ReadByte() // until the parent closes the pipe
		return
	}
	p := profile(t)
	holder := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestOpen$")
	holder.Env = append(os.Environ(), "HOLD_LOCK="+string(p))
	stdin, err := holder.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := holder.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(stdout).ReadString('\n'); line != "locked\n" {
		t.Fatalf("got %q, %v", line, err)
	}
	if err := p.Use("ada.html", []string{"id1"}); !errors.Is(err, ErrOpen) {
		t.Errorf("got %v", err)
	}
	if got, _ := os.ReadFile(p.prefs()); string(got) != prefs {
		t.Error("settings changed while Thunderbird was open")
	}
	stdin.Close()
	holder.Wait()
	if err := p.Use("ada.html", []string{"id1"}); err != nil {
		t.Errorf("once closed: %v", err)
	}
}

func TestDefaultProfile(t *testing.T) {
	const profiles = "[Profile1]\nName=default\nIsRelative=1\nPath=Profiles/old\nDefault=1\n\n[Profile0]\nPath=Profiles/new\n"
	const install = "[Install712D]\nDefault=Profiles/new\nLocked=1\n"
	for name, tc := range map[string]struct{ ini, want string }{
		"install wins": {install + profiles, "Profiles/new"},
		"older format": {profiles, "Profiles/old"},
		"same twice":   {install + "[InstallAAAA]\nDefault=Profiles/new\n", "Profiles/new"},
		"two profiles": {install + "[InstallAAAA]\nDefault=Profiles/other\n", ""},
		"none":         {"[General]\nStartWithLastProfile=1\n", ""},
	} {
		if got, err := defaultProfile(tc.ini); got != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("%s: got %q, %v", name, got, err)
		}
	}
}
