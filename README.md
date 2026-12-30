# emailsign

Generate an HTML email signature that looks like a GitHub repository card, with your stack as the language bar.

![Example signature for the fictional Ada Lovelace: name, job title, skills, contact details, PGP fingerprint and a bar coloured by technology](docs/preview.png)

I apply for different kinds of work, and each one calls for a different job title, scope and stack. Editing the HTML by hand every time got old. `emailsign` keeps what never changes in a file, asks for the rest, and writes one signature per job.

## Install

You need Go 1.26 or later, and GnuPG with your secret key in its keyring.

```bash
go install github.com/caffe-doppio/emailsign/cmd/emailsign@latest
```

## Set up

Copy [.env.example](.env.example) to `~/.config/emailsign/.env` and fill it in.

| Key | Value |
| --- | --- |
| `SIG_FIRST_NAME`, `SIG_LAST_NAME` | As displayed |
| `SIG_PHONE` | International format, with the spacing you want shown |
| `SIG_LINKEDIN`, `SIG_GITHUB` | Handles alone, not URLs |
| `SIG_LOCATION` | City, as displayed |
| `SIG_SIRET` | French business ID, 14 digits, checksum verified |
| `SIG_PHOTO_URL` | `https://` URL of a square photo or logo, shown as a 72 px circle. Crop transparent margins: they make it look smaller |
| `SIG_PGP_KEY` | Fingerprint, key ID or email address that selects one key |

Every key is required. The file is read, never written. Use `-env path/to/file` for another location.

## Use

```console
$ emailsign
PGP key is valid: 0123456789ABCDEF0123456789ABCDEF01234567
Job title: IT Consultant
Scope or key skills, comma-separated: business software, AI integration, product ownership
Stack in percent, such as Go 45, Python 30, Shell 25: Go 45, Python 30, Shell 25
Wrote ada_it-consultant.html
```

If the file exists, `emailsign` asks before overwriting it. The stack must add up to 100%.

To install the signature, paste the HTML source if your mail client accepts it. Otherwise open the file in a browser, select all, copy, and paste into the signature editor.

The small GitHub icon links to this repository. To remove or replace it, edit [signature.html.tmpl](internal/signature/signature.html.tmpl) and rebuild.

### PGP key

The fingerprint comes from GnuPG, not from the `.env` file. `emailsign` stops if the key is revoked, expired, disabled or missing, or if `SIG_PGP_KEY` matches several usable keys. It asks for the *secret* key, so you cannot advertise a key you are unable to use.

### Colours

[colors.css](internal/signature/colors.css) holds the language colours from [GitHub Linguist](https://github.com/github-linguist/linguist) (MIT License) and is embedded in the binary. Names are not case-sensitive.

To add a tool that is not a language, or change a colour, create `colors.css` next to your `.env`:

```css
[data-lang="Grist"] { background-color: #16b378; }
```

## Email compatibility

The output is a table with inline styles, at most 600 px wide. It uses web-safe fonts, fixed image dimensions, and an explicit white background for dark mode. It has no `<style>`, no script and no non-ASCII byte.

I have checked the rendering in Firefox and Infomaniak Mail. Outlook for Windows ignores `border-radius` and shows a square photo.

## Development

```bash
go test ./...
go test -tags mutation ./internal/mutation
go run ./cmd/leakcheck
```

There are no dependencies outside the standard library.

**Mutation tests** remove one guard at a time, such as the SIRET checksum or the overwrite prompt, and expect the tests to fail. The [list](internal/mutation/mutation_test.go) is short and written by hand.

**`leakcheck`** fails if the repository contains a phone number, a SIRET, an upper-case PGP fingerprint or a `SIG_*` assignment that is not in `.env.example`. It checks current files, not past commits, and does not detect names, handles or photo URLs on their own. Run it before you commit: once CI sees a value, it is already public.

## License

[EUPL-1.2](LICENSE). The colours in `colors.css` come from GitHub Linguist and the icon from [Octicons](https://github.com/primer/octicons), both under the MIT License. The GitHub logo is a trademark of GitHub, Inc.
