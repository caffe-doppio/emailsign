// Command emailsign asks for a job title, a scope and a stack, previews the
// matching HTML email signature and writes it in the current directory. On request, it also
// installs the signature in an Infomaniak mailbox or in Thunderbird.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/caffe-doppio/emailsign/internal/infomaniak"
	"github.com/caffe-doppio/emailsign/internal/signature"
	"github.com/caffe-doppio/emailsign/internal/thunderbird"
)

func main() {
	envPath := flag.String("env", defaultEnv(), "file holding the SIG_* values; an optional colors.css is read next to it")
	push := flag.Bool("push", false, "also install the signature in the Infomaniak mailbox set in infomaniak.env, next to the -env file")
	local := flag.Bool("thunderbird", false, "also install the signature in the default Thunderbird profile of this computer")
	photo := flag.String("upload-photo", "", "send this image to Infomaniak, print its URL and stop")
	flag.Parse()
	var err error
	if *photo != "" {
		err = uploadPhoto(context.Background(), os.Stdout, *envPath, infomaniak.API, *photo)
	} else {
		err = run(context.Background(), os.Stdin, os.Stdout, *envPath, infomaniak.API, *push, *local)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "emailsign:", err)
		os.Exit(1)
	}
}

func defaultEnv() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir() // without a home, the open error names the path
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "emailsign", ".env")
}

func run(ctx context.Context, in io.Reader, out io.Writer, envPath, api string, push, local bool) error {
	env, err := os.Open(envPath)
	if err != nil {
		return fmt.Errorf("%w\nstart from .env.example", err)
	}
	defer env.Close()
	card := signature.Card{}
	if card.Profile, err = signature.ParseEnv(envPath, env); err != nil {
		return err
	}
	w := newWizard(in, out)
	if w.screen {
		fmt.Fprintln(out, w.paint(cyan, logo))
	}
	fmt.Fprintln(out, "Hello,", w.paint(bold, card.FirstName))

	var mailbox infomaniak.Mailbox
	if push { // fail before the questions, not after
		if mailbox, err = openMailbox(envPath, api); err != nil {
			return err
		}
	}
	var profile thunderbird.Profile
	if local {
		if profile, err = thunderbird.Find(); err != nil {
			return err
		}
	}

	palette, err := signature.DefaultPalette()
	if err != nil {
		return err
	}
	cssPath := filepath.Join(filepath.Dir(envPath), "colors.css")
	css, err := os.ReadFile(cssPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := palette.Add(string(css)); err != nil {
		return fmt.Errorf("%s: %w", cssPath, err)
	}

	gpgCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var renewal string
	if card.Fingerprint, renewal, err = signature.Fingerprint(gpgCtx, card.PGPKey); err != nil {
		return err
	}
	w.done("your PGP key is valid", card.Fingerprint)
	if renewal != "" {
		fmt.Fprintln(out, w.paint(yellow, "! "+renewal))
	}

	historyPath := filepath.Join(filepath.Dir(envPath), "answers.json")
	past, err := readHistory(historyPath)
	if err != nil {
		return err
	}
	if past != nil && w.keyboard != nil {
		fmt.Fprintln(out, w.paint(dim, "Enter keeps a line, or edit it first"))
	}

	var path, checked string
	var mode int
	deliver := func(html []byte) error {
		if local {
			if err := installLocally(w, profile, path, html); err != nil {
				return err
			}
		}
		if push {
			return install(ctx, w, mailbox, card, html)
		}
		return nil
	}
	for {
		err = w.ask("Job title", past.suggest("").Job, func(s string) (err error) {
			card.Job = s
			path, err = signature.Filename(card.FirstName, s)
			return err
		})
		if err != nil {
			return err
		}

		if path != checked { // no second question after a trip back from the preview
			checked, mode = path, os.O_EXCL
			if _, err := os.Lstat(path); err == nil {
				overwrite, err := w.confirm(path + " exists. Overwrite?")
				if err != nil {
					return err
				}
				if !overwrite {
					fmt.Fprintln(out, "Kept", path)
					if !push && !local {
						return nil
					}
					kept, err := os.ReadFile(path)
					if err != nil {
						return err
					}
					return deliver(kept)
				}
				mode = os.O_TRUNC
			}
		}

		if err := askSkills(w, past.suggest(card.Job), palette, &card); err != nil {
			return err
		}
		w.preview(card)
		right, err := w.confirm("Does it look right?")
		if err != nil {
			return err
		}
		past = past.with(card)
		if right {
			break
		}
	}

	html, err := signature.Render(card)
	if err != nil {
		return err
	}
	if err := write(path, mode, html); err != nil {
		return err
	}
	if mode == os.O_TRUNC {
		w.done("your new signature is updated", path)
	} else {
		w.done("your new signature is ready", path)
	}
	if err := past.write(historyPath); err != nil { // the signature itself is safe
		fmt.Fprintln(out, "Warning: answers not kept for next time:", err)
	}
	return deliver(html)
}

func askSkills(w wizard, previous answers, palette signature.Palette, card *signature.Card) error {
	err := w.ask("Scope or key skills, comma-separated", previous.Scope, func(s string) error {
		card.Scope = nil
		for item := range strings.SplitSeq(s, ",") {
			if item = strings.TrimSpace(item); item != "" {
				card.Scope = append(card.Scope, item)
			}
		}
		if card.Scope == nil {
			return errors.New("give at least one")
		}
		return nil
	})
	if err != nil {
		return err
	}
	for {
		var off *signature.TotalError
		err := w.ask("Stack in percent, such as Go 45, Python 30, Shell 25", previous.Stack, func(s string) (err error) {
			previous.Stack = s
			card.Stack, err = signature.ParseStack(s, palette)
			var ok bool
			if off, ok = errors.AsType[*signature.TotalError](err); ok && off.Scaled != nil {
				return nil // settled below
			}
			return err
		})
		if err != nil || off == nil {
			return err
		}
		use, err := w.confirm(fmt.Sprintf("The total is %d%%. Scale it to %s?", off.Total, signature.Card{Stack: off.Scaled}.StackLabel()))
		if err != nil {
			return err
		}
		if use {
			card.Stack = off.Scaled
			return nil
		}
	}
}

func openMailbox(envPath, api string) (infomaniak.Mailbox, error) {
	path := filepath.Join(filepath.Dir(envPath), "infomaniak.env")
	f, err := os.Open(path)
	if err != nil {
		return infomaniak.Mailbox{}, err
	}
	defer f.Close()
	return infomaniak.ParseEnv(path, f, api)
}

func uploadPhoto(ctx context.Context, out io.Writer, envPath, api, path string) error {
	mailbox, err := openMailbox(envPath, api)
	if err != nil {
		return err
	}
	image, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	url, err := mailbox.Upload(ctx, image)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	fmt.Fprintf(out, "SIG_PHOTO_URL=%s\n", url)
	return nil
}

// install creates the signature named after the job, or replaces it, then
// offers to make it the default.
func install(ctx context.Context, w wizard, mailbox infomaniak.Mailbox, card signature.Card, html []byte) error {
	name := "emailsign: " + card.Job
	before, err := mailbox.Signatures(ctx)
	if err != nil {
		return err
	}
	if before.Forced {
		fmt.Fprintln(w.out, "Note: an administrator forces the signature of this mailbox.")
	}
	existing, err := before.Named(name)
	if err != nil {
		return err
	}
	var id int
	if existing == nil {
		if id, err = mailbox.Create(ctx, name, card.FirstName+" "+card.LastName, string(html)); err != nil {
			return err
		}
	} else {
		id = existing.ID
		replace, err := w.confirm(fmt.Sprintf("Infomaniak already has %q. Replace it?", name))
		if err != nil {
			return err
		}
		if !replace {
			fmt.Fprintf(w.out, "Kept %q on Infomaniak\n", name)
			return nil
		}
		if err := mailbox.Update(ctx, id, string(html)); err != nil {
			return err
		}
	}

	// Read it back: the API may accept the HTML and still store something else.
	after, err := mailbox.Signatures(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(after.List, func(s infomaniak.Signature) bool { return s.ID == id })
	if at < 0 {
		return fmt.Errorf("signature %d was sent but is not in the mailbox", id)
	}
	stored := after.List[at]
	w.done("your signature is on Infomaniak", fmt.Sprintf("%q, sent as %s <%s>", name, stored.FullName, stored.Sender))
	if lost := infomaniak.Lost(string(html), stored.Content); lost != nil {
		fmt.Fprintf(w.out, "Warning: Infomaniak changed or removed %s\n", strings.Join(lost, ", "))
	}

	if after.Default != nil && *after.Default == id {
		return nil
	}
	use, err := w.confirm("Use it by default for new messages?")
	if err != nil || !use {
		return err
	}
	if err := mailbox.SetDefault(ctx, id, after.DefaultReply); err != nil {
		return err
	}
	fmt.Fprintln(w.out, "Default signature changed")
	return nil
}

func write(path string, mode int, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|mode, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}
