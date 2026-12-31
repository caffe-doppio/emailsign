# AGENTS.md

For AI agents, whichever tool runs them. emailsign is a Go command that writes an HTML email signature. The [README](README.md) describes what it does; this file holds what an agent would otherwise get wrong.

- Someone asked you to make their signature: read [Running emailsign](#running-emailsign).
- Someone asked you to change the code: read [Changing the code](#changing-the-code) and [Personal data](#personal-data).

## Running emailsign

### Leave these to the person

- **Their details.** Never invent a value for `~/.config/emailsign/.env`, not even a placeholder that passes validation. Ask.
- **`infomaniak.env`.** It holds an API token. Do not open it, print it or ask for its content in a chat. Give the person the variable names and let them fill it in.
- **`-push`, `-thunderbird` and `-upload-photo`.** They change a mailbox or a mail client, and an uploaded photo is public. Use them only when asked for by name or by effect.
- **The PGP key.** emailsign may print a `gpg --quick-set-expire` command. Pass it on, do not run it.
- **`prefs.js`.** Do not edit it by hand, and do not quit Thunderbird yourself.

### Without a terminal

There is no flag for the answers. Through a pipe, emailsign reads one answer per line, in this order:

| # | Question | Asked |
| --- | --- | --- |
| 1 | Job title | Always |
| 2 | Overwrite the file? `y` or `n` | If `firstname_job-title.html` is in the current directory |
| 3 | Scope, comma-separated | Always |
| 4 | Stack, such as `Go 45, Python 30, Shell 25` | Always |
| 5 | Scale the stack? `y` or `n` | If the total is not 100 |
| 6 | Does it look right? `y` or `n` | Always |

A refused answer is asked again and takes the next line, which shifts all the others. So make the total 100, and check whether the file exists before you start. An empty line keeps the previous answer shown in brackets.

Preview first, by ending with `n`. Nothing is written, and the exit code is 1 because the input ends:

```bash
printf '%s\n' 'IT Consultant' 'business software, AI integration' 'Go 45, Python 30, Shell 25' n | emailsign
```

Show the card to the person. Once they agree, run it again with `y`. `-push` and `-thunderbird` ask more questions after these: hand the terminal over to the person rather than guessing the answers.

## Changing the code

### Map

| Path | Role |
| --- | --- |
| `cmd/emailsign` | Flags, questions, preview, and the order of operations |
| `cmd/leakcheck` | Fails on personal data in the repository |
| `internal/signature` | Validation, PGP key, stack, and the HTML template |
| `internal/infomaniak`, `internal/thunderbird` | One package per destination |
| `internal/envfile` | Strict `KEY=value` parser |
| `internal/mutation` | Removes each guard and expects a test to fail |

### Checks

Run them all before you hand over. They are those of [CI](.github/workflows/ci.yml), and none needs the network:

```bash
export GOPROXY=off GOTOOLCHAIN=local
go build ./...
test -z "$(gofmt -l .)"
go vet -tags mutation ./...
go fix -diff ./...
go test -race ./...
go test -tags mutation ./internal/mutation
go run ./cmd/leakcheck
```

CI also runs `govulncheck`, which does need the network.

### Rules

- **Standard library only.** `go.mod` has no `require`, and `GOPROXY=off` keeps it so. Do not add a dependency: open an issue.
- **Go 1.26 is the floor**, whatever toolchain you have. Do not raise the `go` line to use a newer API.
- **A new guard needs a test that fails without it.** Add an entry to [`mutation_test.go`](internal/mutation/mutation_test.go). Each entry finds its line by exact text, once: if you reword a guarded line, update its entry.
- **Tests stay in their sandbox.** Never the real API, keyring, mailbox or Thunderbird profile. Copy `setup` in [`main_test.go`](cmd/emailsign/main_test.go): temporary directories and a stand-in `gpg`.
- **Ask before writing over anything**, and treat a no, or the end of the input, as a refusal.
- **HTML goes through `html/template`**, as tables with inline styles. Mail clients drop `<style>`, classes and modern layout. After a change to the template, look at the result in a mail client: no test does it for you.
- **Do not move or rename `docs/github-mark.png`.** Signatures already sent load it from `main`.
- **Comments starting with `ponytail:`** mark a limit chosen on purpose and when to lift it. They are not a to-do list.
- **[`docs/infomaniak.md`](docs/infomaniak.md) separates seen, documented and unverified.** Write "seen" only for what you observed on the live API, with the date.

### Commits

One concern per commit, in English: a [gitmoji](https://gitmoji.dev/), then `type(scope): description`, in the imperative. The body says why. Stage files by name, never with `git add .` or `git add -A`.

Do not commit, push, tag or publish unless the person asked for it. A published release is immutable: its tag can never be moved or reused.

## Personal data

The repository is public, and this tool handles phone numbers, business IDs and keys.

- Use Ada's values from [`.env.example`](.env.example) in tests, docs, screenshots and issues. They are the only ones `leakcheck` accepts.
- Run `leakcheck` before every commit, not after: once pushed, a value is public.
- It does not see names, handles, photo URLs, mailbox names or images. Read your diff for those.
- Generated signatures (`*.html`) and `.env` files are ignored by git. Do not force them in.

<!-- epistem:begin
convention: epistem/1.2.0
legend:
  nature : 🔗 inference · 💭 hypothesis · 💬 unverified · ➖ unverifiable
  cycle  : 🔜 to verify · 🔢 to quantify · ✔️ confirmed · ✖️ refuted
ai:
  assisted: true
  model: claude-opus-5-6
  scope: writing
  framework: AI Fluency 4D (Delegation, Description, Discernment, Diligence)
  accountability: Sasha
doc:
  version: 0.01.000
  versioning: pridever/0.2.0 (https://pridever.org/)
  demarque: false
epistem:end -->
