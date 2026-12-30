package main

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func wizardRun(t *testing.T, env, input string) string {
	t.Helper()
	var out bytes.Buffer
	if err := run(t.Context(), strings.NewReader(input), &out, env, "", false, false); err != nil {
		t.Fatalf("%v\n%s", err, &out)
	}
	return out.String()
}

func TestAnswersAreSuggested(t *testing.T) {
	env := setup(t)
	wizardRun(t, env, typed)
	wizardRun(t, env, "Data engineer\npipelines\nSQL 100\ny\n")

	// Enter keeps the latest answers, y overwrites, y accepts the preview.
	const path = "ada_data-engineer.html"
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := wizardRun(t, env, "\ny\n\n\ny\n")
	if got, _ := os.ReadFile(path); !bytes.Equal(got, first) {
		t.Error("confirming every answer changed the signature")
	}
	if !strings.Contains(out, "Hello, Ada\n") || !strings.Contains(out, "your new signature is updated: "+path) || strings.Contains(out, "\x1b") {
		t.Errorf("unexpected output:\n%s", out)
	}

	// An older job brings its own answers back.
	if out := wizardRun(t, env, "consultant it\ny\n\n\ny\n"); !strings.Contains(out, "Go 60%, Python 40%") {
		t.Errorf("answers of another job:\n%s", out)
	}
}

func TestPreviewRefused(t *testing.T) {
	env := setup(t)
	if err := os.WriteFile("ada_dev.html", []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Refused, then the input ends: nothing is written.
	err := run(t.Context(), strings.NewReader("CTO\nIA\nGo 100\nn\n"), io.Discard, env, "", false, false)
	if _, statErr := os.Lstat("ada_cto.html"); err == nil || statErr == nil {
		t.Errorf("written after a no: %v", err)
	}

	// The second round starts from the first, and a new name is checked again.
	out := wizardRun(t, env, "CTO\nIA\nGo 100\nn\nDev\nn\n")
	if got, _ := os.ReadFile("ada_dev.html"); string(got) != "mine" || !strings.Contains(out, "Job title [CTO]") {
		t.Errorf("file %q, output:\n%s", got, out)
	}
}

func TestScaleIsAsked(t *testing.T) {
	env := setup(t)
	out := wizardRun(t, env, "CTO\nIA\nGo 60, C 60\nn\nGo 70, C 30\ny\n")
	if !strings.Contains(out, "Scale it to Go 50%, C 50%?") || !strings.Contains(out, "Go 70%") {
		t.Errorf("unexpected output:\n%s", out)
	}
	if out := wizardRun(t, env, "Dev\nIA\nGo 60, C 60\ny\ny\n"); !strings.Contains(out, "C 50%") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestBrokenAnswers(t *testing.T) {
	env := setup(t)
	path := filepath.Join(filepath.Dir(env), "answers.json")
	if err := os.WriteFile(path, []byte(`[{"title":"CTO"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := run(t.Context(), strings.NewReader(typed), io.Discard, env, "", false, false)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("got %v", err)
	}
}

func TestEdit(t *testing.T) {
	const stack = "Go 45, Python 30"
	for name, tc := range map[string]struct{ keys, want string }{
		"confirm":            {"\r", stack},
		"append":             {", C 25\r", stack + ", C 25"},
		"backspace":          {"\x7f\x7f55\r", "Go 45, Python 55"},
		"arrows":             {"\x1b[D\x1b[D\x1b[D!\x1b[C\x1bOC?\r", "Go 45, Python! 3?0"},
		"home and delete":    {"\x01\x1b[3~\x1b[3~C\r", "C 45, Python 30"},
		"home, end keys":     {"\x1b[H<\x1b[F>\r", "<" + stack + ">"},
		"words":              {"\x1bb\x1b[1;5D\x1bf 3\x1bf\x17\r", "Go 45, Python 3 "},
		"erase word":         {"\x1b\x7f\x17R 55\r", "Go 45, R 55"},
		"erase line":         {"\x15é\r", "é"},
		"erase to the end":   {"\x01\x06\x06\x0b 100\r", "Go 100"},
		"past both ends":     {"\x1b[C\x01\x1b[D\x7f\r", stack},
		"other keys ignored": {"\x1b[A\x1b[15~\t\r", stack},
	} {
		got, err := edit(bufio.NewReader(strings.NewReader(tc.keys)), io.Discard, stack, 5)
		if err != nil || got != tc.want {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, tc.want)
		}
	}
	for name, keys := range map[string]string{"Ctrl-C": "\x03", "Ctrl-D": "\x15\x04", "end of input": "abc"} {
		if got, err := edit(bufio.NewReader(strings.NewReader(keys)), io.Discard, stack, 80); err == nil {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

func TestWrap(t *testing.T) {
	for text, want := range map[string]string{
		"":                "",
		"one two three":   "one two|three",
		"abcdefghijkl mn": "abcdefgh|ijkl mn",
		"éééé éééé":       "éééé|éééé",
	} {
		lines := wrap(text, 8)
		if got := strings.Join(lines, "|"); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestPreviewIsAligned(t *testing.T) {
	out := wizardRun(t, setup(t), "Développeuse\n"+strings.Repeat("intégration, ", 20)+"\nGo 33, C 33, Rust 33, Shell 1\ny\n")
	widths := map[int]int{}
	for line := range strings.Lines(out) {
		if strings.ContainsAny(line, "╭│╰") || strings.HasPrefix(line, "██") {
			widths[utf8.RuneCountInString(line)]++
		}
	}
	if len(widths) != 1 {
		t.Errorf("line widths %v:\n%s", widths, out)
	}
}

func TestBanner(t *testing.T) {
	var plain, colored bytes.Buffer
	wizard{out: &plain}.banner()
	wizard{out: &colored, color: true}.banner()
	if strings.ContainsAny(plain.String(), "~\x1b") || strings.Contains(colored.String(), "~") {
		t.Errorf("a mark or a colour is left:\n%s\n%s", &plain, &colored)
	}
	if n := strings.Count(logo, "~"); n != 6 {
		t.Errorf("%d rows of lettering are marked, want 6", n)
	}
}

func TestANSI(t *testing.T) {
	for hex, want := range map[string]string{"#000000": "38;5;16", "#ffffff": "38;5;231", "#00ADD8": "38;5;38"} {
		if got := ansi(hex); got != want {
			t.Errorf("%s: got %s, want %s", hex, got, want)
		}
	}
}
