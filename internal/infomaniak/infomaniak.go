// Package infomaniak manages the signatures of one Infomaniak mailbox.
package infomaniak

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/caffe-doppio/emailsign/internal/envfile"
)

// API is the production server.
const API = "https://api.infomaniak.com"

var (
	tokenRE   = regexp.MustCompile(`^[A-Za-z0-9._~+/=-]+$`)
	hostingRE = regexp.MustCompile(`^[0-9]+$`)
	mailboxRE = regexp.MustCompile(`^[A-Za-z0-9._+-]+$`)
)

// Mailbox is the mailbox whose signatures are managed.
type Mailbox struct {
	api, token, hosting, name string
}

// ParseEnv reads the IK_* values.
func ParseEnv(name string, r io.Reader, api string) (Mailbox, error) {
	m := Mailbox{api: api}
	err := envfile.Read(name, r, []envfile.Field{
		{Key: "IK_TOKEN", Dst: &m.token, Valid: tokenRE.MatchString, Want: "an API token"},
		{Key: "IK_MAIL_HOSTING", Dst: &m.hosting, Valid: hostingRE.MatchString, Want: "the numeric ID of the mail service"},
		{Key: "IK_MAILBOX", Dst: &m.name, Valid: mailboxRE.MatchString, Want: "the part of the address before the @"},
	})
	return m, err
}

// Signature is one signature as the API returns it.
type Signature struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	FullName string `json:"full_name"`
	Sender   string `json:"sender"`
	Content  string `json:"content"`
}

// Signatures is the list for the mailbox, with its defaults.
type Signatures struct {
	List         []Signature `json:"signatures"`
	Default      *int        `json:"default_signature_id"`
	DefaultReply *int        `json:"default_reply_signature_id"`
	Forced       bool        `json:"is_forced"`
}

// Named returns the signature with this name, or nil. Nothing in the API
// documentation makes names unique; choosing between two would be a guess.
func (s Signatures) Named(name string) (*Signature, error) {
	var found *Signature
	for i := range s.List {
		if s.List[i].Name != name {
			continue
		}
		if found != nil {
			return nil, fmt.Errorf("signatures %d and %d are both named %q: rename or delete one", found.ID, s.List[i].ID, name)
		}
		found = &s.List[i]
	}
	return found, nil
}

// Signatures lists the signatures of the mailbox.
func (m Mailbox) Signatures(ctx context.Context) (Signatures, error) {
	var s Signatures
	err := m.call(ctx, http.MethodGet, "", nil, &s)
	if err == nil && s.List == nil { // an empty mailbox gives [], not nothing
		err = errors.New("infomaniak: the answer holds no signature list")
	}
	return s, err
}

// Create adds a signature and returns its ID. fullName is the sender name that
// recipients see.
func (m Mailbox) Create(ctx context.Context, name, fullName, content string) (int, error) {
	var created Signature
	err := m.call(ctx, http.MethodPost, "", map[string]string{"name": name, "fullname": fullName, "content": content}, &created)
	if err == nil && created.ID == 0 {
		err = errors.New("infomaniak: the answer holds no signature ID")
	}
	return created.ID, err
}

// Update replaces the HTML of a signature and leaves its other settings alone.
func (m Mailbox) Update(ctx context.Context, id int, content string) error {
	return m.call(ctx, http.MethodPatch, fmt.Sprintf("/%d", id), map[string]string{"content": content}, nil)
}

// SetDefault makes a signature the default for new messages. The API sets both
// defaults at once, so the current one for replies is sent back as it is.
func (m Mailbox) SetDefault(ctx context.Context, id int, reply *int) error {
	return m.call(ctx, http.MethodPost, "/set_defaults", map[string]*int{
		"default_signature_id": &id, "default_reply_signature_id": reply,
	}, nil)
}

// Upload stores an image and returns its URL.
func (m Mailbox) Upload(ctx context.Context, image []byte) (string, error) {
	kind := http.DetectContentType(image)
	if !slices.Contains([]string{"image/png", "image/jpeg", "image/gif"}, kind) {
		return "", errors.New("want a PNG, JPEG or GIF image")
	}
	var stored struct {
		Image string `json:"image"`
	}
	// Bare base64: a data: URL gives HTTP 500, seen on 2026-12-30.
	data := base64.StdEncoding.EncodeToString(image)
	err := m.call(ctx, http.MethodPost, "/upload", map[string]string{"image": data}, &stored)
	if err == nil && stored.Image == "" {
		err = errors.New("infomaniak: the answer holds no image URL")
	}
	return stored.Image, err
}

// call sends one request on the signatures of the mailbox and decodes the
// answer into data, unless it is nil. The documented answer wraps its content in
// {"result", "data"}, but /upload returns it bare (seen on 2026-12-30), so both
// are read. Callers check that what they need is there.
func (m Mailbox) call(ctx context.Context, method, path string, body, data any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(encoded)
	}
	url := fmt.Sprintf("%s/1/mail_hostings/%s/mailboxes/%s/signatures%s", m.api, m.hosting, m.name, path)
	req, err := http.NewRequestWithContext(ctx, method, url, payload)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var answer struct {
		Result string          `json:"result"`
		Data   json.RawMessage `json:"data"`
		Error  struct {
			Code        string `json:"code"`
			Description string `json:"description"`
		} `json:"error"`
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return err
	}
	decodeErr := json.Unmarshal(raw, &answer)
	if resp.StatusCode/100 != 2 || answer.Result == "error" {
		detail := cmp.Or(strings.TrimSpace(answer.Error.Code+" "+answer.Error.Description), "no detail")
		return fmt.Errorf("infomaniak: HTTP %d: %s%s", resp.StatusCode, detail, hint(resp.StatusCode))
	}
	if decodeErr != nil {
		return fmt.Errorf("infomaniak: %w", decodeErr)
	}
	if data == nil {
		return nil
	}
	if answer.Data != nil {
		raw = answer.Data
	}
	if err := json.Unmarshal(raw, data); err != nil {
		return fmt.Errorf("infomaniak: %w", err)
	}
	return nil
}

func hint(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return "\nthe token is wrong, expired or revoked"
	case http.StatusForbidden:
		return "\nthe scope of the token does not cover this"
	case http.StatusNotFound:
		return "\ncheck IK_MAIL_HOSTING and IK_MAILBOX"
	}
	return ""
}

var (
	landmarkRE = regexp.MustCompile(`(?:href|src)="([^"]+)"|(#[0-9A-Fa-f]{6})`)
	rgbRE      = regexp.MustCompile(`rgb\((\d+), ?(\d+), ?(\d+)\)`)
)

// Lost returns the links, images and colours of sent that are not in stored.
// Infomaniak rewrites the HTML it receives, so the two never match exactly.
func Lost(sent, stored string) []string {
	var lost []string
	stored = strings.ToLower(html.UnescapeString(stored))
	stored = rgbRE.ReplaceAllStringFunc(stored, func(s string) string { // same colour, other notation
		var r, g, b int
		fmt.Sscanf(strings.ReplaceAll(s, " ", ""), "rgb(%d,%d,%d)", &r, &g, &b)
		return fmt.Sprintf("#%02x%02x%02x", r, g, b)
	})
	for _, m := range landmarkRE.FindAllStringSubmatch(sent, -1) {
		landmark := html.UnescapeString(m[1] + m[2])
		if !strings.Contains(stored, strings.ToLower(landmark)) && !slices.Contains(lost, landmark) {
			lost = append(lost, landmark)
		}
	}
	return lost
}
