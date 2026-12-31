<div align="center">

# ✍🏼 emailsign

**An email signature that looks like a GitHub repository card.**<br>
Your stack is the language bar, your PGP fingerprint comes straight from GnuPG, a new job title takes three questions, and Infomaniak and Thunderbird users can skip the copy-paste.

[![CI](https://github.com/caffe-doppio/emailsign/actions/workflows/ci.yml/badge.svg)](https://github.com/caffe-doppio/emailsign/actions/workflows/ci.yml)
[![License: EUPL-1.2](https://img.shields.io/badge/license-EUPL--1.2-blue)](LICENSE)
[![Go 1.26+](https://img.shields.io/badge/go-1.26+-00ADD8?logo=go&logoColor=white)](go.mod)
[![Standard library only](https://img.shields.io/badge/dependencies-none-brightgreen)](go.mod)

![Example signature: Ada Lovelace, IT Consultant, with three key skills, a round avatar, phone, LinkedIn, GitHub and location, then SIRET and PGP fingerprint, and a bar at the bottom in the GitHub colours of Go, Python and Shell](docs/preview.png)

<sub>Ada's details are fictional. The bar reads Go 45%, Python 30%, Shell 25%, for those who know the colours.</sub>

</div>

> [!NOTE]
> **Made for freelancers in France.** Every field is required, including the SIRET, the French business ID.

## Contents

- [✍🏼 emailsign](#-emailsign)
  - [Contents](#contents)
  - [Why](#why)
  - [How it works](#how-it-works)
    - [✍🏼 One signature per job](#-one-signature-per-job)
    - [Change one line, keep the rest](#change-one-line-keep-the-rest)
    - [Your stack as a language bar](#your-stack-as-a-language-bar)
    - [🔑 A PGP key that works](#-a-pgp-key-that-works)
    - [HTML that mail clients accept](#html-that-mail-clients-accept)
    - [🚀 Straight into Infomaniak](#-straight-into-infomaniak)
    - [Or into Thunderbird](#or-into-thunderbird)
    - [No network unless you ask](#no-network-unless-you-ask)
  - [Install](#install)
  - [Usage](#usage)
    - [Configuration](#configuration)
    - [PGP key](#pgp-key)
    - [Colours](#colours)
    - [Infomaniak](#infomaniak)
    - [Thunderbird](#thunderbird)
  - [Mail clients](#mail-clients)
  - [Development](#development)
  - [License](#license)

## Why

I am a bit of a Swiss Army knife: business software, AI integration, product ownership. So I often adapt my signature to the mission. It is a simple edit, but why do it by hand when a small CLI can?

emailsign keeps what never changes in a file, asks for the rest, and writes one signature per job.

I like to share what I make for myself, so here it is, for my fellow freelance nerds.

## How it works

### ✍🏼 One signature per job

Your details live in one file. The wizard asks for the job title, the scope and the stack, shows a preview, then writes `firstname_job-title.html`. It asks before overwriting.

### Change one line, keep the rest

Your last answers are already filled in: Enter keeps a line, or edit it in place. If the stack no longer adds up to 100%, it offers to scale it.

### Your stack as a language bar

In percent, in the colours GitHub uses. It says a lot to those who can read it, and stays out of the way for everyone else.

### 🔑 A PGP key that works

The fingerprint is read from your keyring. A revoked, expired or disabled key stops the tool. Thirty days before the end, it gives you the command to renew.

### HTML that mail clients accept

A table with inline styles, web-safe fonts and fixed image sizes, on a white background that holds in dark mode.

### 🚀 Straight into Infomaniak

With `-push`, the signature goes to your mailbox through the [@Infomaniak](https://github.com/Infomaniak) API. It asks before replacing one or changing the default.

### Or into Thunderbird

With `-thunderbird`, the file goes into your local profile and the settings point to it, for the addresses you choose.

### No network unless you ask

Without `-push` or `-upload-photo`, emailsign only reads your files and your keyring, and writes the HTML file and your answers. `-thunderbird` adds your local profile, still without network.

## Install

Requires Go 1.26 or later, and GnuPG with your secret key in its keyring.

```bash
go install github.com/caffe-doppio/emailsign/cmd/emailsign@latest
```

Then copy [`.env.example`](.env.example) to `~/.config/emailsign/.env` and [fill it in](#configuration).

If an AI agent runs or changes emailsign for you, point it at [`AGENTS.md`](AGENTS.md).

## Usage

<img src="docs/demo.gif" width="640" alt="Recording of emailsign in a terminal. Ada types a job title, a scope and a stack, sees a preview of the card with its colour bar, answers y, and the signature is written. The full text is below.">

<details>
<summary>The same session as text</summary>

```console
$ emailsign
Hello, Ada
✔ your PGP key is valid: 0123456789ABCDEF0123456789ABCDEF01234567
Job title
› IT Consultant
Scope or key skills, comma-separated
› business software, AI integration, product ownership
Stack in percent, such as Go 45, Python 30, Shell 25
› Go 45, Python 30, Shell 25

╭──────────────────────────────────────────────────────────────────╮
│ Ada Lovelace                                                     │
│ IT Consultant                                                    │
│ business software · AI integration · product ownership           │
│                                                                  │
│ +33 6 39 98 12 34 · ada-lovelace-example · octocat · London, UK  │
│ SIRET 123 456 782 00010                                          │
│ PGP 0123456789ABCDEF0123456789ABCDEF01234567                     │
╰──────────────────────────────────────────────────────────────────╯
██████████████████████████████▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒▒
█ Go 45% ▓ Python 30% ▒ Shell 25%
Does it look right? (y/n)
› y
✔ your new signature is ready: ada_it-consultant.html
```

</details>

The usual shell keys work in a line: arrows, Home, End, Ctrl-A, Ctrl-E, Ctrl-U, Ctrl-W. Answer `n` to the preview to go through the lines again. In a terminal, the bar has its colours, unless `NO_COLOR` is set.

Your answers are kept in `answers.json`, next to your `.env`, one entry per job: type the title of an older one to get its scope and stack back.

On Infomaniak, [`-push`](#infomaniak) installs it for you, and so does [`-thunderbird`](#thunderbird) on your computer. Elsewhere, paste the HTML source into your mail client if it has an HTML editor. Otherwise, open the file in a browser, select all, copy, and paste into the signature settings.

### Configuration

Read from `~/.config/emailsign/.env`, or the file given to `-env`.

| Variable | Meaning |
| --- | --- |
| `SIG_FIRST_NAME`, `SIG_LAST_NAME` | As displayed |
| `SIG_PHONE` | International format, with the spacing you want shown |
| `SIG_LINKEDIN`, `SIG_GITHUB` | Handles alone, not URLs |
| `SIG_LOCATION` | City, as displayed |
| `SIG_SIRET` | 14 digits, checksum verified |
| `SIG_PHOTO_URL` | `https://` URL of a square photo or logo, shown as a 72 px circle. Crop transparent margins: they make it look smaller |
| `SIG_PGP_KEY` | Fingerprint, key ID or email address that selects one key |

### PGP key

emailsign looks for a *secret* key, so you cannot advertise a key you are unable to use. If `SIG_PGP_KEY` matches several usable keys, it lists them and stops: set it to one fingerprint.

When the key has less than 30 days left, or has expired, emailsign prints the command that extends it by a year. It never runs it: your key is yours to change.

```console
✔ your PGP key is valid: 0123456789ABCDEF0123456789ABCDEF01234567
! the primary key expires on 2027-01-14. To renew for a year:
  gpg --quick-set-expire 0123456789ABCDEF0123456789ABCDEF01234567 1y
Then share your public key again. The fingerprint stays the same.
```

It looks at the encryption and signing subkeys too. When the encryption one has expired, GnuPG still calls the key valid, but nobody can write to you encrypted.

Renewing keeps the fingerprint, so your signatures stay correct. Your contacts need the new public key, though: send it wherever you published it. If your primary key is kept offline, run the command where it is. A revoked key cannot be renewed: create another one and update `SIG_PGP_KEY`.

### Colours

[`colors.css`](internal/signature/colors.css) holds the language colours of [GitHub Linguist](https://github.com/github-linguist/linguist) and is embedded in the binary. Names are not case-sensitive, common synonyms work (`JS`, `py`, `cpp`, `golang`, `bash`), and the total must be 100%.

To add a tool that is not a language, or change a colour, create a `colors.css` next to your `.env`. The first name is the one displayed, the others are synonyms:

```css
[data-lang="PostgreSQL"], [data-lang="postgres"] { background-color: #336791; }
```

The small GitHub icon links to this repository. To remove or replace it, edit [`signature.html.tmpl`](internal/signature/signature.html.tmpl) and rebuild.

### Infomaniak

Create a token in the [Manager](https://manager.infomaniak.com/v3/ng/profile/user/token/list), with the `mail` scope and an expiry date.

> [!CAUTION]
> The token gives access to your mailbox settings, and lasts forever unless you set an expiry date. Never commit it.

Then write `infomaniak.env` next to your `.env`, readable by you alone (`chmod 600`):

| Variable | Meaning |
| --- | --- |
| `IK_TOKEN` | The API token |
| `IK_MAIL_HOSTING` | Numeric ID of your mail service |
| `IK_MAILBOX` | The part of your address before the `@` |

```bash
emailsign -push                      # generate, then install in the mailbox
emailsign -upload-photo photo.png    # host a photo, print the SIG_PHOTO_URL line
```

The signature is named after the job, such as `emailsign: IT Consultant`. If it exists, emailsign asks before replacing it. It then reads the signature back and lists any link, image or colour that Infomaniak changed. Making it the default is a separate question, and your default for replies never changes.

> [!TIP]
> To install a signature you already generated, give the same job title and answer `n` to the overwrite question.

What the API does, including where it departs from its documentation: [`docs/infomaniak.md`](docs/infomaniak.md).

### Thunderbird

```bash
emailsign -thunderbird    # generate, then install in Thunderbird
```

emailsign copies the signature to `emailsign/` in your default profile, then asks, for each of your addresses, whether to use it. Thunderbird must be closed at that moment, since it writes its settings back when it quits: if it is open, emailsign waits for you.

Once an address uses a signature, generating it again only replaces the file, and Thunderbird can stay open. `-push` and `-thunderbird` work together.

| System | Profiles |
| --- | --- |
| macOS | `~/Library/Thunderbird` |
| Linux packages | `~/.thunderbird` |
| Flatpak, Snap, Windows | Not supported |

Three settings change in `prefs.js`: `attach_signature`, `sig_file` and `sig_file-rel`. The previous version is kept next to it, as `prefs.js.before-emailsign`. To go back, quit Thunderbird and rename it to `prefs.js`.

## Mail clients

**Infomaniak Mail** Checked, pasted as HTML and with `-push`
**Thunderbird** Checked. The settings written by `-thunderbird` were checked with version 162 on macOS 26.7.3

Issues with a screenshot and contributions for other mail clients are welcome

## Development

```bash
go test ./...
go test -tags mutation ./internal/mutation   # remove each guard, expect a failure
go run ./cmd/leakcheck                       # before every commit
python3 docs/demo.py                         # record docs/demo.gif again
```

The [mutation tests](internal/mutation/mutation_test.go) are a short list written by hand: the SIRET checksum, the revoked key, the overwrite prompts and a few others. The Infomaniak tests run against a local stand-in, never the real API, and the Thunderbird tests against a temporary profile. `demo.py` films the real program with Ada's details, and needs [ImageMagick](https://imagemagick.org/) and the [JetBrainsMono Nerd Font](https://www.nerdfonts.com/font-downloads).

`leakcheck` fails on a phone number, a SIRET, an upper-case PGP fingerprint, an API token, an Infomaniak service ID or a `SIG_*` or `IK_*` assignment that is not in `.env.example`. It reads current files, not past commits, and does not detect names, handles or photo URLs on their own. CI runs it too, but by then the value is already public.

## License

[EUPL-1.2](LICENSE).

> The colours in `colors.css` come from GitHub Linguist and the icon from [Octicons](https://github.com/primer/octicons), both under the MIT License. The GitHub logo is a trademark of GitHub, Inc.

> [!TIP]
> Compatible Licences according to Article 5 EUPL :
>
> - GNU General Public License (GPL) v. 2, v. 3
> - GNU Affero General Public License (AGPL) v. 3
> - Open Software License (OSL) v. 2.1, v. 3.0
> - Eclipse Public License (EPL) v. 1.0
> - CeCILL v. 2.0, v. 2.1
> - Mozilla Public Licence (MPL) v. 2
> - Québec Free and Open-Source Licence - Reciprocity (LiLiQ-R) or Strong Reciprocity (LiLiQ-R+).
> - GNU Lesser General Public Licence (LGPL) v. 2.1, v. 3
> - Creative Commons Attribution-ShareAlike v. 3.0 Unported (CC BY-SA 3.0) for works other than software
> - European Union Public Licence (EUPL) v. 1.1, v. 1.2

<!-- epistem:begin
convention: epistem/1.2.0
legend:
  nature : 🔗 inference · 💭 hypothesis · 💬 unverified · ➖ unverifiable
  cycle  : 🔜 to verify · 🔢 to quantify · ✔️ confirmed · ✖️ refuted
ai:
  assisted: true
  model: claude-opus-5-6
  scope: code, tests, writing
  framework: AI Fluency 4D (Delegation, Description, Discernment, Diligence)
  accountability: Sasha
doc:
  version: 0.01.000
  versioning: pridever/0.2.0 (https://pridever.org/)
  demarque: false
epistem:end -->
