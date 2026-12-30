package envfile

import (
	"strings"
	"testing"
)

func TestRead(t *testing.T) {
	var a, b string
	fields := []Field{{"A", &a, NotEmpty, "text"}, {"B", &b, NotEmpty, "text"}}
	if err := Read("f", strings.NewReader("# note\n\nA = 'x y'\nB=1=2\n"), fields); err != nil || a != "x y" || b != "1=2" {
		t.Errorf("got %q, %q, %v", a, b, err)
	}
	for input, want := range map[string]string{
		"A=1\nB=2\nC=3":  "f:3: unknown key C",
		"A=1\nB=2\nA=3":  "f:3: A is set twice",
		"A=1":            "f: B is missing",
		"A=1\nsecret":    "f:2: want KEY=value",
		"A=1\nB=":        "f:2: B: want text",
		"":               "A is missing",
		"A=1\nB=2\n=sec": "f:3: unknown key",
	} {
		err := Read("f", strings.NewReader(input), fields)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", input, err, want)
		} else if strings.Contains(err.Error(), "sec") {
			t.Errorf("%q: the value is quoted in %v", input, err)
		}
	}
}
