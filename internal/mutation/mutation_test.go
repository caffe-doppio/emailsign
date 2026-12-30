//go:build mutation

// Package mutation removes one guard at a time and expects the tests to fail.
// The list is short and written by hand: one entry per guard worth keeping.
package mutation

import (
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

var mutants = []struct{ name, file, old, new string }{
	{"unknown key accepted", "internal/envfile/envfile.go", "if !known {", "if !known && false {"},
	{"SIRET checksum ignored", "internal/signature/env.go", "sum%10 == 0", "true"},
	{"plain http photo", "internal/signature/env.go", `u.Scheme == "https"`, "true"},
	{"stack over or under 100", "internal/signature/stack.go", "total != 100", "false"},
	{"malformed colour skipped", "internal/signature/stack.go", `len(rules) != strings.Count(css, "{")`, "false"},
	{"synonym keeps the old colour", "internal/signature/stack.go", "if t == old {", "if t == old && false {"},
	{"revoked key accepted", "internal/signature/pgp.go", `"r": "revoked", `, ""},
	{"first of several keys", "internal/signature/pgp.go", "switch len(usable) {", "switch min(len(usable), 1) {"},
	{"expired subkey unnoticed", "internal/signature/pgp.go", `add(use.name, last, " "+last.fingerprint)`, ""},
	{"replaced subkey reported", "internal/signature/pgp.go", "part.expires > last.expires", "last.fingerprint == \"\""},
	{"HTML not escaped", "internal/signature/render.go", `"html/template"`, `"text/template"`},
	{"path in a job title", "internal/signature/render.go", "!unicode.IsLetter(r) && !unicode.IsDigit(r)", "unicode.IsSpace(r)"},
	{"overwrite after a no", "cmd/emailsign/main.go", "if !overwrite {", "if !overwrite && false {"},
	{"unseen overwrite", "cmd/emailsign/main.go", "if path != checked {", "if checked == \"\" {"},
	{"written after a no to the preview", "cmd/emailsign/main.go", "if right {", "if right || true {"},
	{"stack scaled after a no", "cmd/emailsign/main.go", "if use {\n", "if use || true {\n"},
	{"answers of another job", "cmd/emailsign/answers.go", "strings.EqualFold(a.Job, job) }); i >= 0", "false }); i >= 0"},
	{"replace after a no", "cmd/emailsign/main.go", "if !replace {", "if !replace && false {"},
	{"reply default lost", "cmd/emailsign/main.go", "SetDefault(ctx, id, after.DefaultReply)", "SetDefault(ctx, id, nil)"},
	{"API error ignored", "internal/infomaniak/infomaniak.go", `resp.StatusCode/100 != 2 || answer.Result == "error"`, "false"},
	{"bare answer refused", "internal/infomaniak/infomaniak.go", "if answer.Data != nil {", "if true {"},
	{"changed HTML unnoticed", "internal/infomaniak/infomaniak.go", "!strings.Contains(stored, strings.ToLower(landmark)) && ", "false && "},
	{"homonym chosen", "internal/infomaniak/infomaniak.go", "if found != nil {", "if false {"},
	{"Thunderbird open", "internal/thunderbird/lock_unix.go", "return nil, ErrOpen", "return func() error { return nil }, nil"},
	{"relative path forgotten", "internal/thunderbird/thunderbird.go", `{"sig_file-rel", quote("[ProfD]" + folder + "/" + name)},`, ""},
	{"Thunderbird changed after a no", "cmd/emailsign/thunderbird.go", "if accepted {", "if accepted || true {"},
	{"dashes taken for a token", "cmd/leakcheck/main.go", "!strings.ContainsFunc(s, unicode.IsDigit) || strings.ToLower(s) == s || strings.ToUpper(s) == s", "!strings.ContainsFunc(s, unicode.IsDigit) && false"},
	{"leak not reported", "cmd/leakcheck/main.go", "if leaks > 0 {", "if false {"},
}

func TestMutants(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	gotest := func(args ...string) (string, error) {
		cmd := exec.Command("go", append([]string{"test"}, args...)...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := gotest("./..."); err != nil {
		t.Fatalf("the tests fail without any mutation:\n%s", out)
	}
	for _, m := range mutants {
		t.Run(m.name, func(t *testing.T) {
			t.Parallel()
			file := filepath.Join(root, filepath.FromSlash(m.file))
			pkg := "./" + path.Dir(m.file)
			source, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(string(source), m.old); n != 1 {
				t.Fatalf("%q found %d times in %s, want 1", m.old, n, m.file)
			}
			// -overlay swaps the file for the compiler only, the tree is untouched.
			dir := t.TempDir()
			mutated, overlay := filepath.Join(dir, "mutated.go"), filepath.Join(dir, "overlay.json")
			if err := os.WriteFile(mutated, []byte(strings.Replace(string(source), m.old, m.new, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			spec, err := json.Marshal(map[string]map[string]string{"Replace": {file: mutated}})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(overlay, spec, 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := gotest("-vet=off", "-overlay", overlay, pkg)
			switch {
			case err == nil:
				t.Error("survived: no test protects this guard")
			case !strings.Contains(out, "--- FAIL") && !strings.Contains(out, "panic:"):
				// Not a caught mutant: it does not compile, or go itself failed.
				t.Errorf("no test ran:\n%s", out)
			}
		})
	}
}
