package infomaniak

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

const conf = "IK_TOKEN=secret\nIK_MAIL_HOSTING=42\nIK_MAILBOX=ada\n"

func TestParseEnvRefusesAnAddress(t *testing.T) {
	_, err := ParseEnv("x.env", strings.NewReader(strings.Replace(conf, "ada", "ada@example.org", 1)), API)
	if err == nil || !strings.Contains(err.Error(), "x.env:3: IK_MAILBOX") {
		t.Errorf("got %v", err)
	}
}

func TestNamed(t *testing.T) {
	s := Signatures{List: []Signature{{ID: 1, Name: "a"}, {ID: 2, Name: "b"}, {ID: 3, Name: "b"}}}
	if got, err := s.Named("a"); err != nil || got == nil || got.ID != 1 {
		t.Errorf("a: %v, %v", got, err)
	}
	if got, err := s.Named("c"); err != nil || got != nil {
		t.Errorf("c: %v, %v", got, err)
	}
	if _, err := s.Named("b"); err == nil {
		t.Error("one of two signatures with the same name was chosen")
	}
}

func TestErrors(t *testing.T) {
	for answer, want := range map[string]string{
		`{"result":"error","error":{"code":"forbidden","description":"Missing scope"}}`: "HTTP 403: forbidden Missing scope\nthe scope",
		`<html>gateway</html>`: "HTTP 403: no detail",
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(answer))
		}))
		m, err := ParseEnv("x.env", strings.NewReader(conf), server.URL)
		if err != nil {
			t.Fatal(err)
		}
		_, err = m.Signatures(t.Context())
		server.Close()
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("got %v, want %q and no token", err, want)
		}
	}
}

func TestLost(t *testing.T) {
	sent := `<a href="tel:&#43;33" style="color: #1F2328"><img src="https://example.org/a?b&amp;c">`
	if lost := Lost(sent, `<style></style><img src="https://example.org/a?b&c"><a href='tel:+33' style="color: rgb(31, 35, 40)">`); lost != nil {
		t.Errorf("only rewritten, but got %v", lost)
	}
	if lost := Lost(sent, `<img src="https://example.org/a?b&amp;c">`); !slices.Equal(lost, []string{"tel:+33", "#1F2328"}) {
		t.Errorf("got %v", lost)
	}
}

// The three shapes an answer can take: documented, bare as /upload sends it, and
// neither.
func TestAnswerShapes(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n")
	for answer, want := range map[string]string{
		`{"result":"success","data":{"image":"https://example.org/a"}}`: "https://example.org/a",
		`{"image":"https://example.org/a"}`:                             "https://example.org/a",
		`{"result":"success"}`:                                          "",
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Write([]byte(answer))
		}))
		m, err := ParseEnv("x.env", strings.NewReader(conf), server.URL)
		if err != nil {
			t.Fatal(err)
		}
		got, err := m.Upload(t.Context(), png)
		_, listErr := m.Signatures(t.Context())
		server.Close()
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%s: got %q, %v", answer, got, err)
		}
		if listErr == nil {
			t.Errorf("%s: read as an empty list of signatures", answer)
		}
	}
}
