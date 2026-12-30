// Package envfile reads KEY=value files strictly: unknown, repeated, missing or
// malformed keys are errors. Messages never quote a value, which is personal.
package envfile

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Field is one expected key, all of them required.
type Field struct {
	Key   string
	Dst   *string
	Valid func(string) bool
	Want  string // what a valid value looks like, for the error message
}

// NotEmpty accepts any value but the empty one.
func NotEmpty(s string) bool { return s != "" }

// Read fills the fields from r. name is the file name used in errors.
func Read(name string, r io.Reader, fields []Field) error {
	byKey := map[string]Field{}
	for _, f := range fields {
		byKey[f.Key] = f
	}
	seen := map[string]bool{}
	scanner := bufio.NewScanner(r)
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("%s:%d: want KEY=value", name, n)
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if len(value) > 1 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		f, known := byKey[key]
		if !known {
			return fmt.Errorf("%s:%d: unknown key %s", name, n, key)
		}
		if seen[key] {
			return fmt.Errorf("%s:%d: %s is set twice", name, n, key)
		}
		seen[key] = true
		if !f.Valid(value) {
			return fmt.Errorf("%s:%d: %s: want %s", name, n, key, f.Want)
		}
		*f.Dst = value
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	var missing []error
	for _, f := range fields {
		if !seen[f.Key] {
			missing = append(missing, fmt.Errorf("%s: %s is missing", name, f.Key))
		}
	}
	return errors.Join(missing...)
}
