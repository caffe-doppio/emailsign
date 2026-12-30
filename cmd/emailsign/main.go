// Command emailsign asks for a job title, a scope and a stack, and writes the
// matching HTML email signature in the current directory.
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
	"strings"
	"time"

	"github.com/caffe-doppio/emailsign/internal/signature"
)

func main() {
	envPath := flag.String("env", defaultEnv(), "file holding the SIG_* values; an optional colors.css is read next to it")
	flag.Parse()
	if err := run(context.Background(), os.Stdin, os.Stdout, *envPath); err != nil {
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

func run(ctx context.Context, in io.Reader, out io.Writer, envPath string) error {
	env, err := os.Open(envPath)
	if err != nil {
		return fmt.Errorf("%w\nstart from .env.example", err)
	}
	defer env.Close()
	card := signature.Card{}
	if card.Profile, err = signature.ParseEnv(envPath, env); err != nil {
		return err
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
		overwrite := false
		err := w.ask(path+" exists. Overwrite? (y/n)", func(s string) error {
			switch strings.ToLower(s) {
			case "y", "yes":
				overwrite = true
			case "n", "no":
			default:
				return errors.New("answer y or n")
			}
			return nil
		})
		if err != nil {
			return err
		}
		if !overwrite {
			fmt.Fprintln(out, "Kept", path)
			return nil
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
