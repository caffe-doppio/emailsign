package signature

import (
	"errors"
	"os"
	"strings"
	"testing"
)

const example = "../../.env.example"

func exampleEnv(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestParseEnv(t *testing.T) {
	env := exampleEnv(t)
	p, err := ParseEnv(example, strings.NewReader(env))
	if err != nil {
		t.Fatal(err)
	}
	if p.FirstName != "Ada" || p.Phone != "+33 6 39 98 12 34" || p.SIRET != "12345678200010" {
		t.Errorf("unexpected profile: %+v", p)
	}

	for name, tc := range map[string]struct{ old, new, want string }{
		"empty value":  {"SIG_LAST_NAME=Lovelace", "SIG_LAST_NAME=", "want a name"},
		"bad checksum": {"SIG_SIRET=12345678200010", "SIG_SIRET=12345678200011", "valid checksum"},
		"local phone":  {"SIG_PHONE=+33 6", "SIG_PHONE=06", "international number"},
		"http photo":   {"SIG_PHOTO_URL=https:", "SIG_PHOTO_URL=http:", "https:// URL"},
		"full URL":     {"SIG_GITHUB=octocat", "SIG_GITHUB=https://github.com/octocat", "handle alone"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseEnv(example, strings.NewReader(strings.Replace(env, tc.old, tc.new, 1)))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want an error with %q", err, tc.want)
			}
		})
	}
}

func TestPalette(t *testing.T) {
	p, err := DefaultPalette()
	if err != nil {
		t.Fatal(err)
	}
	if got := p["go"]; got != (Tech{"Go", "#00ADD8"}) {
		t.Errorf("Go is %v", got)
	}
	if err := p.Add(`[data-lang="Grist"] { background-color: #16b378; }`); err != nil || p["grist"].Color != "#16b378" {
		t.Errorf("custom colour: %v, %v", p["grist"], err)
	}
	if err := p.Add(`[data-lang="JavaScript"] { background-color: #000000; }`); err != nil || p["js"] != (Tech{"JavaScript", "#000000"}) {
		t.Errorf("js after a new colour for JavaScript: %v, %v", p["js"], err)
	}
	if err := p.Add(`[data-lang="Grist"], [data-lang="gr"] { background-color: #16b378; }`); err != nil || p["gr"].Name != "Grist" {
		t.Errorf("custom synonym: %v, %v", p["gr"], err)
	}
	if err := p.Add(`.grist { color: green; }`); err == nil {
		t.Error("a malformed rule was skipped silently")
	}
}

func TestParseStack(t *testing.T) {
	p, err := DefaultPalette()
	if err != nil {
		t.Fatal(err)
	}
	stack, err := ParseStack("python 30, Go 45%, Jupyter Notebook 25", p)
	if err != nil {
		t.Fatal(err)
	}
	if got := (Card{Stack: stack}).StackLabel(); got != "Go 45%, Python 30%, Jupyter Notebook 25%" {
		t.Errorf("got %s", got)
	}
	stack, err = ParseStack("Go 45, JS 35, py 10, CPP 5, docker 5", p)
	if got := (Card{Stack: stack}).StackLabel(); err != nil || got != "Go 45%, JavaScript 35%, Python 10%, C++ 5%, Dockerfile 5%" {
		t.Errorf("synonyms: got %s, %v", got, err)
	}
	for input, want := range map[string]string{
		"JS 50, node 50":  "JavaScript is listed twice",
		"":                "cannot read",
		"Go":              "cannot read",
		"Go 100, C 0":     "leave it out",
		"Go 50, go 50":    "listed twice",
		"Go 50, Nope 50":  `no colour for "Nope"`,
		"Go 50, C 49":     "total is 99%",
		"Go 100, C 1":     "total is 101%",
		"Go 60.5, C 39.5": "whole percentage",
	} {
		if _, err := ParseStack(input, p); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want an error with %q", input, err, want)
		}
	}
}

func TestScale(t *testing.T) {
	p, err := DefaultPalette()
	if err != nil {
		t.Fatal(err)
	}
	for input, want := range map[string]string{
		"Go 45, JS 35, Rust 15, C++ 5, Python 20": "Go 38%, JavaScript 29%, Python 17%, Rust 12%, C++ 4%",
		"Go 1, C 1, Rust 1":                       "Go 34%, C 33%, Rust 33%",
		"Go 60":                                   "Go 100%",
		"Go 999, C 1":                             "", // C would vanish
	} {
		_, err := ParseStack(input, p)
		off, ok := errors.AsType[*TotalError](err)
		if !ok {
			t.Errorf("%s: got %v", input, err)
			continue
		}
		if got := (Card{Stack: off.Scaled}).StackLabel(); got != want {
			t.Errorf("%s: got %q, want %q", input, got, want)
		}
	}
}

func TestPickKey(t *testing.T) {
	key := func(validity, fpr, caps string) string {
		return "sec:" + validity + ":255:22:X:1:::u:::" + caps + ":::\nfpr:::::::::" + fpr +
			":\nssb:u:255:18:Y:1::::::e:::\nfpr:::::::::SUBKEY:\n"
	}
	good, revoked := key("u", "GOOD", "scESC"), key("r", "OLD", "sc")
	if got, err := pickKey(revoked + good); got != "GOOD" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
	for name, tc := range map[string]struct{ colons, want string }{
		"none":      {"", "no usable"},
		"revoked":   {revoked, "OLD is revoked"},
		"expired":   {key("e", "OLD", "sc"), "OLD is expired"},
		"disabled":  {key("u", "OLD", "scESCD"), "OLD is disabled"},
		"certify":   {key("u", "OLD", "cC"), "unable to sign or encrypt"},
		"ambiguous": {good + key("u", "OTHER", "scSC"), "several usable keys"},
	} {
		if _, err := pickKey(tc.colons); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want an error with %q", name, err, tc.want)
		}
	}
}

func TestRender(t *testing.T) {
	p, err := ParseEnv(example, strings.NewReader(exampleEnv(t)))
	if err != nil {
		t.Fatal(err)
	}
	html, err := Render(Card{
		Profile: p, Fingerprint: "GOOD", Job: "Développeuse <script>", Scope: []string{"R&D", "IA"},
		Stack: []Share{{Tech{"Go", "#00ADD8"}, 60}, {Tech{"C++", "#f34b7d"}, 40}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"D&#233;veloppeuse &lt;script&gt;",
		"R&amp;D &#183; IA",
		`href="tel:&#43;33639981234"`,
		"SIRET 123 456 782 00010</td>",
		"London, UK",
		`title="Go 60%, C&#43;&#43; 40%"`, // Infomaniak drops aria-label
		"border-collapse: separate",       // a client that sets collapse makes the frame wider than the bar
		`width="60%" height="12" bgcolor="#00ADD8"`,
		`src="https://github.com/octocat.png" alt="Ada Lovelace" width="72" height="72"`,
	} {
		if !strings.Contains(string(html), want) {
			t.Errorf("missing %s", want)
		}
	}
	// A frame around the bar would add a grey pixel to each end of it.
	if n := strings.Count(string(html), "border: 1px"); n != 0 {
		t.Errorf("%d full borders", n)
	}
	// html/template writes ZgotmplZ in place of a value it judges unsafe.
	if strings.Contains(string(html), "ZgotmplZ") {
		t.Error("a value was filtered out")
	}
	for _, b := range html {
		if b > 127 {
			t.Fatal("output is not ASCII")
		}
	}
}

func TestFilename(t *testing.T) {
	for job, want := range map[string]string{
		"Consultant IT":   "ada_consultant-it.html",
		"../../UI / UX":   "ada_ui-ux.html",
		"Développeur C++": "ada_développeur-c.html",
	} {
		if got, err := Filename("Ada", job); got != want || err != nil {
			t.Errorf("%s: got %q, %v", job, got, err)
		}
	}
	if _, err := Filename("Ada", "../"); err == nil {
		t.Error("an empty name was accepted")
	}
}
