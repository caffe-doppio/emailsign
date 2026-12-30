package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caffe-doppio/emailsign/internal/signature"
)

// The lettering is the "standard" font of figlet, with ' for the backtick that a
// raw string cannot hold. A ~ marks where "sign" starts, in another colour.
const logo = `                      _ _~     _
  ___ _ __ ___   __ _(_) |~___(_) __ _ _ __
 / _ \ '_ ' _ \ / _' | | ~/ __| |/ _' | '_ \
|  __/ | | | | | (_| | | ~\__ \ | (_| | | | |
 \___|_| |_| |_|\__,_|_|_~|___/_|\__, |_| |_|
                         ~       |___/
  your stack, your key, your signature
`

// SGR codes, see ECMA-48.
const (
	bold   = "1"
	dim    = "2"
	red    = "31"
	green  = "32"
	yellow = "33"
	cyan   = "36"
)

type wizard struct {
	in       *bufio.Reader
	out      io.Writer
	keyboard *os.File // set when answers can be edited in place
	screen   bool     // out is a terminal
	color    bool
	cols     int
}

// newWizard uses the terminal when there is one. Through a pipe, it reads plain
// lines and prints plain text.
func newWizard(in io.Reader, out io.Writer) wizard {
	w := wizard{in: bufio.NewReader(in), out: out, cols: 80}
	f, ok := out.(*os.File)
	if !ok || os.Getenv("TERM") == "dumb" {
		return w
	}
	if info, err := f.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return w
	}
	w.screen, w.color = true, os.Getenv("NO_COLOR") == ""
	if f, ok := in.(*os.File); ok {
		if size, err := stty(f, "size"); err == nil { // fails when f is no terminal
			w.keyboard = f
			_, cols, _ := strings.Cut(size, " ")
			if n, err := strconv.Atoi(cols); err == nil && n > 0 {
				w.cols = n
			}
		}
	}
	return w
}

// stty changes or reads the terminal settings. The standard library cannot, and
// the command is part of POSIX.
func stty(terminal *os.File, args ...string) (string, error) {
	cmd := exec.Command("stty", args...)
	cmd.Stdin = terminal
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func (w wizard) paint(code, s string) string {
	if !w.color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (w wizard) banner() {
	for line := range strings.SplitSeq(logo, "\n") {
		email, sign, _ := strings.Cut(line, "~")
		fmt.Fprintln(w.out, w.paint(cyan, email)+w.paint(green, sign))
	}
}

func (w wizard) done(message, detail string) {
	fmt.Fprintln(w.out, w.paint(green, "✔"), message+":", w.paint(dim, detail))
}

func (w wizard) confirm(question string) (yes bool, err error) {
	err = w.ask(question+" (y/n)", "", func(s string) error {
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

// ask repeats the question until accept takes the answer or the input ends. The
// previous answer, or the refused one, is there to be confirmed or edited.
func (w wizard) ask(question, previous string, accept func(string) error) error {
	for {
		line, readErr := w.read(question, previous)
		if line = strings.TrimSpace(line); line != "" {
			err := accept(line)
			if err == nil {
				return nil
			}
			fmt.Fprintln(w.out, " ", w.paint(red, err.Error()))
			previous = line
		}
		if readErr != nil {
			return fmt.Errorf("no answer to %q: %w", question, readErr)
		}
	}
}

func (w wizard) read(question, previous string) (string, error) {
	question = w.paint(cyan, question)
	if w.keyboard == nil {
		if previous != "" {
			question += " [" + previous + "]"
		}
		fmt.Fprint(w.out, question, ": ")
		line, err := w.in.ReadString('\n')
		if err == nil && strings.TrimSpace(line) == "" {
			line = previous
		}
		return line, err
	}

	fmt.Fprintln(w.out, question)
	saved, err := stty(w.keyboard, "-g")
	if err != nil {
		return "", fmt.Errorf("stty: %w", err)
	}
	defer stty(w.keyboard, saved)
	// Without -isig, Ctrl-C would leave the terminal in this state.
	if _, err := stty(w.keyboard, "-icanon", "-echo", "-isig", "-iexten", "min", "1", "time", "0"); err != nil {
		return "", fmt.Errorf("stty: %w", err)
	}
	return edit(w.in, w.out, previous, w.cols-3)
}

// Keys without a control code of their own.
const (
	keyDelete rune = -1 - iota
	keyWordLeft
	keyWordRight
	keyWordErase
	keyUnknown
)

func ctrl(letter rune) rune { return letter & 0x1f }

// edit is a one-line editor with the usual shell keys. A line longer than width
// scrolls sideways.
//
// ponytail: one column per rune, so the cursor is off after an emoji or a CJK
// character. Use a width table if someone needs them in a signature.
func edit(in *bufio.Reader, out io.Writer, text string, width int) (string, error) {
	line := []rune(text)
	at := len(line)
	width = max(width, 1)
	for {
		from := max(0, at-width+1)
		fmt.Fprintf(out, "\r\x1b[K› %s\r\x1b[%dC", string(line[from:min(len(line), from+width)]), 2+at-from)
		key, err := readKey(in)
		if err != nil {
			fmt.Fprintln(out)
			return "", err
		}
		switch key {
		case '\r', '\n':
			fmt.Fprintln(out)
			return string(line), nil
		case ctrl('C'):
			fmt.Fprintln(out)
			return "", errors.New("interrupted")
		case ctrl('D'), keyDelete:
			if key == ctrl('D') && len(line) == 0 {
				fmt.Fprintln(out)
				return "", io.EOF
			}
			if at < len(line) {
				line = slices.Delete(line, at, at+1)
			}
		case 0x7f, '\b':
			if at > 0 {
				at--
				line = slices.Delete(line, at, at+1)
			}
		case ctrl('A'):
			at = 0
		case ctrl('E'):
			at = len(line)
		case ctrl('B'):
			at = max(0, at-1)
		case ctrl('F'):
			at = min(len(line), at+1)
		case ctrl('U'):
			line, at = slices.Delete(line, 0, at), 0
		case ctrl('K'):
			line = line[:at]
		case ctrl('W'), keyWordErase:
			end := at
			at = wordLeft(line, at)
			line = slices.Delete(line, at, end)
		case keyWordLeft:
			at = wordLeft(line, at)
		case keyWordRight:
			for at < len(line) && !wordRune(line[at]) {
				at++
			}
			for at < len(line) && wordRune(line[at]) {
				at++
			}
		default:
			if unicode.IsPrint(key) {
				line = slices.Insert(line, at, key)
				at++
			}
		}
	}
}

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func wordLeft(line []rune, at int) int {
	for at > 0 && !wordRune(line[at-1]) {
		at--
	}
	for at > 0 && wordRune(line[at-1]) {
		at--
	}
	return at
}

// readKey turns the escape sequence of an arrow or an editing key into the
// control code that does the same.
func readKey(in *bufio.Reader) (rune, error) {
	key, _, err := in.ReadRune()
	// The bytes of a sequence arrive together: nothing behind it is a lone Esc.
	if err != nil || key != '\x1b' || in.Buffered() == 0 {
		return key, err
	}
	next, _, err := in.ReadRune()
	if err != nil {
		return 0, err
	}
	switch next {
	case 'b':
		return keyWordLeft, nil
	case 'f':
		return keyWordRight, nil
	case 0x7f:
		return keyWordErase, nil
	case '[', 'O':
	default:
		return keyUnknown, nil
	}
	var params []rune
	for {
		final, _, err := in.ReadRune()
		if err != nil {
			return 0, err
		}
		if final < '@' || final > '~' {
			params = append(params, final)
			continue
		}
		if final == '~' {
			switch string(params) {
			case "1", "7":
				return ctrl('A'), nil
			case "4", "8":
				return ctrl('E'), nil
			case "3":
				return keyDelete, nil
			}
			return keyUnknown, nil
		}
		modified := slices.Contains(params, ';') // with Ctrl, Option or Shift
		switch {
		case final == 'D' && modified:
			return keyWordLeft, nil
		case final == 'D':
			return ctrl('B'), nil
		case final == 'C' && modified:
			return keyWordRight, nil
		case final == 'C':
			return ctrl('F'), nil
		case final == 'H':
			return ctrl('A'), nil
		case final == 'F':
			return ctrl('E'), nil
		}
		return keyUnknown, nil
	}
}

// preview draws the card in box characters.
func (w wizard) preview(card signature.Card) {
	inner := max(min(w.cols, 76)-4, 1)
	border := func(left, right string) {
		fmt.Fprintln(w.out, w.paint(dim, left+strings.Repeat("─", inner+2)+right))
	}
	rows := func(text string, paint func(string) string) {
		for _, line := range wrap(text, inner) {
			padded := line + strings.Repeat(" ", inner-utf8.RuneCountInString(line))
			fmt.Fprintln(w.out, w.paint(dim, "│"), paint(padded), w.paint(dim, "│"))
		}
	}
	style := func(code string) func(string) string {
		return func(s string) string { return w.paint(code, s) }
	}
	plain := func(s string) string { return s }

	// Without colours, shades tell the technologies apart.
	block := func(i int) string {
		if w.color {
			return "█"
		}
		return string([]rune("█▓▒░")[i%4])
	}

	fmt.Fprintln(w.out)
	border("╭", "╮")
	rows(card.FirstName+" "+card.LastName, style(bold))
	rows(card.Job, plain)
	rows(strings.Join(card.Scope, " · "), style(dim))
	rows("", plain)
	rows(strings.Join([]string{card.Phone, card.LinkedIn, card.GitHub, card.Location}, " · "), plain)
	rows("SIRET "+card.GroupedSIRET(), style(dim))
	rows("PGP "+card.Fingerprint, style(dim))
	border("╰", "╯")

	// As in the HTML, the bar is below the frame and as wide.
	bar, legend, sum, width := "", "", 0, inner+4
	for i, s := range card.Stack {
		cells := width*(sum+s.Percent)/100 - width*sum/100
		sum += s.Percent
		bar += w.paint(ansi(s.Color), strings.Repeat(block(i), cells))
		legend += fmt.Sprintf("%s %s %d%%  ", block(i), s.Name, s.Percent)
	}
	fmt.Fprintln(w.out, bar)
	next := 0
	for _, line := range wrap(legend, width) {
		if w.color {
			parts := strings.Split(line, "█")
			for i := range parts[1:] {
				parts[i] += w.paint(ansi(card.Stack[next].Color), "█")
				next++
			}
			line = strings.Join(parts, "")
		}
		fmt.Fprintln(w.out, line)
	}
}

// wrap breaks text at spaces, and inside a word wider than the line.
func wrap(text string, width int) []string {
	var lines []string
	line := []rune{}
	for word := range strings.FieldsSeq(text) {
		r := []rune(word)
		if len(line) > 0 && len(line)+1+len(r) > width {
			lines, line = append(lines, string(line)), nil
		}
		if len(line) > 0 {
			line = append(line, ' ')
		}
		for line = append(line, r...); len(line) > width; line = line[width:] {
			lines = append(lines, string(line[:width]))
		}
	}
	return append(lines, string(line))
}

// ansi is the nearest foreground in the 6x6x6 cube of the 256-colour palette,
// which more terminals know than 24-bit colours. hex is #rrggbb, as the
// palette guarantees.
func ansi(hex string) string {
	rgb, _ := strconv.ParseUint(hex[1:], 16, 32)
	level := func(shift int) int { // the levels are 0, 95, 135, 175, 215 and 255
		switch v := int(rgb >> shift & 0xff); {
		case v < 48:
			return 0
		case v < 115:
			return 1
		default:
			return (v - 35) / 40
		}
	}
	return fmt.Sprintf("38;5;%d", 16+36*level(16)+6*level(8)+level(0))
}
