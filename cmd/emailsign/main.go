// Command emailsign asks for a job title, a scope and a stack, and writes the
// matching HTML email signature in the current directory. On request, it also
// installs the signature in an Infomaniak mailbox.
package main

import (
	"bufio"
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
)

func main() {
	envPath := flag.String("env", defaultEnv(), "file holding the SIG_* values; an optional colors.css is read next to it")
	push := flag.Bool("push", false, "also install the signature in the Infomaniak mailbox set in infomaniak.env, next to the -env file")
	photo := flag.String("upload-photo", "", "send this image to Infomaniak, print its URL and stop")
	flag.Parse()
	var err error
	if *photo != "" {
		err = uploadPhoto(context.Background(), os.Stdout, *envPath, infomaniak.API, *photo)
	} else {
		err = run(context.Background(), os.Stdin, os.Stdout, *envPath, infomaniak.API, *push)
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

func run(ctx context.Context, in io.Reader, out io.Writer, envPath, api string, push bool) error {
	env, err := os.Open(envPath)
	if err != nil {
		return fmt.Errorf("%w\nstart from .env.example", err)
	}
	defer env.Close()
	card := signature.Card{}
	if card.Profile, err = signature.ParseEnv(envPath, env); err != nil {
		return err
	}
	var mailbox infomaniak.Mailbox
	if push { // fail before the questions, not after
		if mailbox, err = openMailbox(envPath, api); err != nil {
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
	if card.Fingerprint, err = signature.Fingerprint(gpgCtx, card.PGPKey); err != nil {
		return err
	}
	fmt.Fprintln(out, "PGP key is valid:", card.Fingerprint)

	w := wizard{bufio.NewReader(in), out}
	var path string
	err = w.ask("Job title", func(s string) (err error) {
		card.Job = s
		path, err = signature.Filename(card.FirstName, s)
		return err
	})
	if err != nil {
		return err
	}

	mode := os.O_EXCL
	if _, err := os.Lstat(path); err == nil {
		overwrite, err := w.confirm(path + " exists. Overwrite?")
		if err != nil {
			return err
		}
		if !overwrite {
			fmt.Fprintln(out, "Kept", path)
			if !push {
				return nil
			}
			kept, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return install(ctx, w, mailbox, card, kept)
		}
		mode = os.O_TRUNC
	}

	err = w.ask("Scope or key skills, comma-separated", func(s string) error {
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
	err = w.ask("Stack in percent, such as Go 45, Python 30, Shell 25", func(s string) (err error) {
		card.Stack, err = signature.ParseStack(s, palette)
		return err
	})
	if err != nil {
		return err
	}

	html, err := signature.Render(card)
	if err != nil {
		return err
	}
	if err := write(path, mode, html); err != nil {
		return err
	}
	fmt.Fprintln(out, "Wrote", path)
	if !push {
		return nil
	}
	return install(ctx, w, mailbox, card, html)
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
	fmt.Fprintf(w.out, "Installed %q on Infomaniak, sent as %s <%s>\n", name, stored.FullName, stored.Sender)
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

type wizard struct {
	in  *bufio.Reader
	out io.Writer
}

func (w wizard) confirm(question string) (yes bool, err error) {
	err = w.ask(question+" (y/n)", func(s string) error {
		switch strings.ToLower(s) {
		case "y", "yes":
			yes = true
		case "n", "no":
		default:
			return errors.New("answer y or n")
		}
		return nil
	})
	return yes, err
}

// ask repeats the question until accept takes the answer or the input ends.
func (w wizard) ask(question string, accept func(string) error) error {
	for {
		fmt.Fprintf(w.out, "%s: ", question)
		line, readErr := w.in.ReadString('\n')
		if line = strings.TrimSpace(line); line != "" {
			err := accept(line)
			if err == nil {
				return nil
			}
			fmt.Fprintln(w.out, " ", err)
		}
		if readErr != nil {
			return fmt.Errorf("no answer to %q: %w", question, readErr)
		}
	}
}
