// Command leakcheck fails when the repository holds a phone number, a SIRET, a
// PGP fingerprint, an API token, an Infomaniak service ID or a SIG_* or IK_*
// assignment that is not in .env.example. It never
// prints the value it found: CI logs are public.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/caffe-doppio/emailsign/internal/signature"
)

const fixture = ".env.example"

var separators = regexp.MustCompile(`[ .\-\x{a0}]`)

var shapes = []struct {
	kind string
	re   *regexp.Regexp
	// key makes two spellings of a value comparable, "" when it is no match.
	key func(string) string
}{
	{"phone number", regexp.MustCompile(`\+[1-9](?:[ .-]?\d){7,14}\b|\b0[1-9](?:[ .-]?\d{2}){4}\b`), func(s string) string {
		s = separators.ReplaceAllString(s, "")
		return s[max(0, len(s)-9):] // same tail for +33 6… and 06…
	}},
	{"SIRET", regexp.MustCompile(`\b\d{3} ?\d{3} ?\d{3} ?\d{5}\b`), func(s string) string {
		if s = separators.ReplaceAllString(s, ""); !signature.ValidSIRET(s) {
			return ""
		}
		return s
	}},
	// Upper case only, as GnuPG prints it: lower case is a git commit hash.
	{"PGP fingerprint", regexp.MustCompile(`\b(?:[0-9A-F]{4}[ \x{a0}]*){9}[0-9A-F]{4}\b`), func(s string) string {
		return separators.ReplaceAllString(s, "")
	}},
	{"API token", regexp.MustCompile(`(?i:bearer)[ \t]+[A-Za-z0-9._~+/=-]{20,}`), strings.TrimSpace},
	// Infomaniak tokens are 80 characters long, seen on 2026-12-30. Mixed case and
	// digits are required, or a Markdown rule of 80 dashes would match.
	{"API token", regexp.MustCompile(`[A-Za-z0-9_-]{80,}`), func(s string) string {
		if len(s) != 80 || !strings.ContainsFunc(s, unicode.IsDigit) || strings.ToLower(s) == s || strings.ToUpper(s) == s {
			return ""
		}
		return s
	}},
	{"Infomaniak service ID", regexp.MustCompile(`mail_hostings/\d{4,}`), strings.TrimSpace},
	{"SIG_* or IK_* value", regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?(?:SIG|IK)_[A-Z_]+[ \t]*=[ \t]*\S.*$`), func(s string) string {
		return strings.TrimPrefix(strings.TrimSpace(s), "export ")
	}},
}

type finding struct {
	line int
	kind string
	key  string
}

func scan(content string) []finding {
	var found []finding
	for _, shape := range shapes {
		for _, at := range shape.re.FindAllStringIndex(content, -1) {
			if key := shape.key(content[at[0]:at[1]]); key != "" {
				line := 1 + strings.Count(content[:at[0]], "\n")
				found = append(found, finding{line, shape.kind, key})
			}
		}
	}
	return found
}

func main() {
	if err := run(context.Background(), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "leakcheck:", err)
		os.Exit(1)
	}
}

// run checks the files git tracks, plus those it would offer to add, in the
// current directory.
//
// ponytail: current files only, not past commits. A value committed and pushed
// is already public; run this before committing, scan `git log -p` if needed.
func run(ctx context.Context, out io.Writer) error {
	example, err := os.ReadFile(fixture)
	if err != nil {
		return err
	}
	allowed := map[string]bool{}
	for _, f := range scan(string(example)) {
		allowed[f.key] = true
	}

	list, err := exec.CommandContext(ctx, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
	if err != nil {
		return fmt.Errorf("git ls-files: %w", err)
	}
	files, leaks := 0, 0
	for name := range strings.SplitSeq(strings.TrimRight(string(list), "\x00"), "\x00") {
		data, err := os.ReadFile(filepath.FromSlash(name))
		if errors.Is(err, fs.ErrNotExist) { // deleted, not yet staged
			continue
		}
		if err != nil {
			return err
		}
		if bytes.IndexByte(data, 0) >= 0 { // binary
			continue
		}
		files++
		for _, f := range scan(string(data)) {
			if !allowed[f.key] {
				leaks++
				fmt.Fprintf(out, "%s:%d: %s not in %s\n", name, f.line, f.kind, fixture)
			}
		}
	}
	if files == 0 {
		return errors.New("no file to check")
	}
	if leaks > 0 {
		return fmt.Errorf("%d value(s) that look personal", leaks)
	}
	fmt.Fprintf(out, "%d files, no leak\n", files)
	return nil
}
