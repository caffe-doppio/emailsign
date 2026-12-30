package main

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	example, err := os.ReadFile("../../" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("git", "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	write(fixture, string(example))
	write("ok.md", "Call 06 39 98 12 34 or +33639981234, SIRET 123 456 782 00010\n"+
		"commit 3d3c42e5aac5ba805825da76410c181273ba90b1 on 20261230152601\n"+
		strings.Repeat("-", 80)+"\nBearer $IK_TOKEN, /1/mail_hostings/{id}\n")
	var out bytes.Buffer
	if err := run(t.Context(), &out); err != nil {
		t.Fatalf("clean repository refused: %v\n%s", err, &out)
	}

	// Split literals: leakcheck reads this file too.
	token := strings.Repeat("aB3-", 20)
	for _, leak := range [][2]string{
		{"phone number", "06 11 " + "22 33 44"},
		{"SIRET", "732 829 " + "320 00074"},
		{"PGP fingerprint", strings.Repeat("ABCD ", 10)},
		{"SIG_* or IK_* value", "IK_" + "TOKEN=abc"},
		{"API token", token},
		{"API token", "authorization: " + "bearer " + token[:30]},
		{"Infomaniak service ID", "GET /1/mail_" + "hostings/123456/mailboxes"},
	} {
		kind, value := leak[0], leak[1]
		write("leak.txt", "\n"+value+"\n")
		out.Reset()
		if err := run(t.Context(), &out); err == nil {
			t.Errorf("%s: not found", kind)
		}
		if want := "leak.txt:2: " + kind; !strings.Contains(out.String(), want) {
			t.Errorf("got %q, want %q", &out, want)
		}
		if strings.Contains(out.String(), value) {
			t.Errorf("%s: the value was printed", kind)
		}
	}
}
