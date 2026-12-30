package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThunderbird(t *testing.T) {
	env := setup(t)
	home := t.TempDir() // never the profile of whoever runs the tests
	t.Setenv("HOME", home)
	if err := run(t.Context(), strings.NewReader(typed), io.Discard, env, "", false, true); err == nil {
		t.Fatal("no profile, no error")
	}
	if left, _ := filepath.Glob("*"); left != nil {
		t.Errorf("the missing profile was noticed too late: %v", left)
	}

	root := filepath.Join(home, ".thunderbird")
	profile := filepath.Join(root, "abc.default")
	if err := os.MkdirAll(profile, 0o700); err != nil {
		t.Fatal(err)
	}
	prefs := filepath.Join(profile, "prefs.js")
	const before = "user_pref(\"mail.identity.id1.useremail\", \"ada@example.org\");\nuser_pref(\"mail.identity.id2.useremail\", \"countess@example.org\");\n"
	for path, content := range map[string]string{
		filepath.Join(root, "profiles.ini"): "[InstallAB]\nDefault=abc.default\n",
		prefs:                               before,
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	install := func(input string) string {
		t.Helper()
		var out bytes.Buffer
		if err := run(t.Context(), strings.NewReader(input), &out, env, "", false, true); err != nil {
			t.Fatalf("%v\n%s", err, &out)
		}
		return out.String()
	}

	install(typed + "n\nn\n")
	if got, _ := os.ReadFile(prefs); string(got) != before {
		t.Errorf("settings changed after a no:\n%s", got)
	}

	// The kept local file is what gets installed, for the chosen address only.
	if err := os.WriteFile("ada_consultant-it.html", []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	install("Consultant IT\nn\ny\nn\n")
	got, _ := os.ReadFile(prefs)
	if !strings.Contains(string(got), `id1.sig_file-rel", "[ProfD]emailsign/ada_consultant-it.html"`) || strings.Contains(string(got), "id2.sig_file") {
		t.Errorf("settings:\n%s", got)
	}
	if copied, _ := os.ReadFile(filepath.Join(profile, "emailsign", "ada_consultant-it.html")); string(copied) != "mine" {
		t.Errorf("copied %q", copied)
	}
	if out := install("Consultant IT\nn\nn\n"); !strings.Contains(out, "already uses it for ada@example.org") {
		t.Errorf("asked twice:\n%s", out)
	}
}
