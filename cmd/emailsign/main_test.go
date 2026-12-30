package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const answers = "Consultant IT\nintégration IA, product ownership\nGo 60, Python 40\n"

// setup moves to an empty directory, with a stand-in gpg first on PATH.
func setup(t *testing.T) (env string) {
	t.Helper()
	env, err := filepath.Abs("../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	gpg := "#!/bin/sh\necho 'sec:u:255:22:X:1:::u:::scESC:::'\necho 'fpr:::::::::0123456789ABCDEF0123456789ABCDEF01234567:'\n"
	if err := os.WriteFile(filepath.Join(bin, "gpg"), []byte(gpg), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Chdir(t.TempDir())
	return env
}

func TestRun(t *testing.T) {
	env := setup(t)
	const path = "ada_consultant-it.html"

	if err := run(t.Context(), strings.NewReader(answers), io.Discard, env); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(first), "0123456789ABCDEF0123456789ABCDEF01234567") {
		t.Error("no fingerprint in the signature")
	}

	// Refusing keeps the file, whatever it holds.
	if err := os.WriteFile(path, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), strings.NewReader("Consultant IT\nmaybe\nn\n"), io.Discard, env); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "mine" {
		t.Error("the file was overwritten after a no")
	}

	// Accepting gives the same bytes as the first run.
	accept := strings.Replace(answers, "\n", "\ny\n", 1)
	if err := run(t.Context(), strings.NewReader(accept), io.Discard, env); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, first) {
		t.Error("the file was not overwritten after a yes")
	}
}

func TestRunStopsWhenInputEnds(t *testing.T) {
	env := setup(t)
	if err := run(t.Context(), strings.NewReader("Consultant IT\nIA\nGo 60\n"), io.Discard, env); err == nil {
		t.Error("a stack at 60% was accepted")
	}
	if left, _ := filepath.Glob("*"); left != nil {
		t.Errorf("files left behind: %v", left)
	}
}
