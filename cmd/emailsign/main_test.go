package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mailbox is a stand-in for the Infomaniak API. It rewrites the HTML it stores,
// as the real one does.
type mailbox struct {
	list     []map[string]any
	defaults map[string]any
	calls    []string
}

func (m *mailbox) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	const base = "/1/mail_hostings/42/mailboxes/ada/signatures"
	reply := func(status int, body any) {
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(body)
	}
	if r.Header.Get("Authorization") != "Bearer good" {
		reply(401, map[string]any{"result": "error", "error": map[string]any{"code": "not_authorized"}})
		return
	}
	call := r.Method + " " + strings.TrimPrefix(r.URL.Path, base)
	var body map[string]any
	if r.Method != http.MethodGet {
		m.calls = append(m.calls, call)
		json.NewDecoder(r.Body).Decode(&body)
	}
	store := func(s map[string]any) {
		s["content"] = "<style></style>" + strings.ReplaceAll(body["content"].(string), "'", "&#039;")
	}
	var data any = true
	switch call {
	case "GET ":
		all := map[string]any{"signatures": m.list, "is_forced": false}
		maps.Copy(all, m.defaults)
		data = all
	case "POST ":
		s := map[string]any{"id": 7, "name": body["name"], "full_name": body["fullname"], "sender": "ada@example.org"}
		store(s)
		m.list = append(m.list, s)
		data = s
	case "PATCH /7":
		store(m.list[0])
	case "POST /set_defaults":
		m.defaults = body
	case "POST /upload":
		if _, err := base64.StdEncoding.DecodeString(body["image"].(string)); err != nil {
			reply(500, map[string]any{"result": "error", "error": map[string]any{"code": "cannot_create_object"}})
			return
		}
		reply(201, map[string]any{"image": "https://example.org/photo.png"}) // no envelope
		return
	default:
		reply(404, map[string]any{"result": "error"})
		return
	}
	reply(200, map[string]any{"result": "success", "data": data})
}

const typed = "Consultant IT\nintégration IA, product ownership\nGo 60, Python 40\ny\n"

// setup moves to an empty directory, with a stand-in gpg first on PATH. env is
// a copy of the example: run writes answers.json next to it.
func setup(t *testing.T) (env string) {
	t.Helper()
	example, err := os.ReadFile("../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	env = filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(env, example, 0o600); err != nil {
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

	if err := run(t.Context(), strings.NewReader(typed), io.Discard, env, "", false, false); err != nil {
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
	if err := run(t.Context(), strings.NewReader("Consultant IT\nmaybe\nn\n"), io.Discard, env, "", false, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "mine" {
		t.Error("the file was overwritten after a no")
	}

	// Accepting gives the same bytes as the first run.
	accept := strings.Replace(typed, "\n", "\ny\n", 1)
	if err := run(t.Context(), strings.NewReader(accept), io.Discard, env, "", false, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, first) {
		t.Error("the file was not overwritten after a yes")
	}
}

func TestRunStopsWhenInputEnds(t *testing.T) {
	env := setup(t)
	if err := run(t.Context(), strings.NewReader("Consultant IT\nIA\nGo 60\n"), io.Discard, env, "", false, false); err == nil {
		t.Error("a stack at 60% was accepted")
	}
	if left, _ := filepath.Glob("*"); left != nil {
		t.Errorf("files left behind: %v", left)
	}
}

// withMailbox copies the example next to an infomaniak.env for the fake server.
func withMailbox(t *testing.T, token string) (env string, fake *mailbox, api string) {
	t.Helper()
	env = setup(t)
	conf := "IK_TOKEN=" + token + "\nIK_MAIL_HOSTING=42\nIK_MAILBOX=ada\n"
	if err := os.WriteFile(filepath.Join(filepath.Dir(env), "infomaniak.env"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	fake = &mailbox{list: []map[string]any{}, defaults: map[string]any{"default_signature_id": 1, "default_reply_signature_id": 3}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return env, fake, server.URL
}

func TestPush(t *testing.T) {
	env, fake, api := withMailbox(t, "good")
	push := func(input string) string {
		t.Helper()
		fake.calls = nil
		var out bytes.Buffer
		if err := run(t.Context(), strings.NewReader(input), &out, env, api, true, false); err != nil {
			t.Fatalf("%v\n%s", err, &out)
		}
		return out.String()
	}

	out := push(typed + "y\n")
	if got := strings.Join(fake.calls, ", "); got != "POST , POST /set_defaults" {
		t.Errorf("first push: %s", got)
	}
	if !strings.Contains(out, "sent as Ada Lovelace <ada@example.org>") || strings.Contains(out, "Warning") {
		t.Errorf("unexpected output:\n%s", out)
	}
	if fake.defaults["default_signature_id"] != 7. || fake.defaults["default_reply_signature_id"] != 3. {
		t.Errorf("defaults: %v, the one for replies must not move", fake.defaults)
	}

	// The local file is kept, then the remote one too.
	push("Consultant IT\nn\nn\n")
	if fake.calls != nil {
		t.Errorf("after a no: %v", fake.calls)
	}

	// The kept local file is what gets installed.
	if err := os.WriteFile("ada_consultant-it.html", []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	push("Consultant IT\nn\ny\n")
	if got := strings.Join(fake.calls, ", "); got != "PATCH /7" || !strings.Contains(fake.list[0]["content"].(string), "mine") {
		t.Errorf("update: %s, %v", got, fake.list[0]["content"])
	}
}

func TestPushRefusedToken(t *testing.T) {
	env, fake, api := withMailbox(t, "expired")
	err := run(t.Context(), strings.NewReader(typed), io.Discard, env, api, true, false)
	if err == nil || !strings.Contains(err.Error(), "HTTP 401: not_authorized") {
		t.Errorf("got %v", err)
	}
	if fake.calls != nil {
		t.Errorf("calls %v", fake.calls)
	}
}

func TestUploadPhoto(t *testing.T) {
	env, _, api := withMailbox(t, "good")
	if err := os.WriteFile("photo.png", []byte("\x89PNG\r\n\x1a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := uploadPhoto(t.Context(), &out, env, api, "photo.png"); err != nil || out.String() != "SIG_PHOTO_URL=https://example.org/photo.png\n" {
		t.Errorf("got %q, %v", &out, err)
	}
	if err := uploadPhoto(t.Context(), &out, env, api, env); err == nil {
		t.Error("a text file was sent as an image")
	}
}
