# Infomaniak signatures API

What emailsign relies on in the API of [@Infomaniak](https://github.com/Infomaniak), and what we learned by using it. The official reference: [Mailboxes > Signatures](https://developer.infomaniak.com/docs/api/get/1/mail_hostings/%7Bservice_mail%7D/mailboxes/%7Bmailbox%7D/signatures).

Three kinds of statements, kept apart:

- **Seen**: observed on the live API on 2026-12-30, with one mailbox on a custom domain.
- **Documented**: read in Infomaniak's OpenAPI file, downloaded the same day (OpenAPI 3.1.0, API version 1.0.0). Not tried unless marked as seen.
- 💬 **Unverified**: neither.

The client is [`internal/infomaniak`](../internal/infomaniak/infomaniak.go).

## Access

- Base URL: `https://api.infomaniak.com`.
- Every request carries `Authorization: Bearer $IK_TOKEN`.
- Tokens are created in the [Manager](https://manager.infomaniak.com/v3/ng/profile/user/token/list). According to [Infomaniak's FAQ](https://www.infomaniak.com/en/support/faq/2582), a token is shown once, lasts forever unless you choose a duration, and is disabled after a year without use.
- Scope: `mail`, according to the official reference. Seen on 2026-12-30: a token with `mail` alone lists signatures. Sent incomplete requests to create, update and upload, it gets the same 422 and 404 answers as a token that also has `workspace:mail`, never a 403. 💬 A complete write with `mail` alone was not tried.

Every route below starts with `/1/mail_hostings/{service_mail}/mailboxes/{mailbox}/signatures`:

| Parameter | Setting | Value |
| --- | --- | --- |
| `service_mail` | `IK_MAIL_HOSTING` | Numeric ID of the mail service |
| `mailbox` | `IK_MAILBOX` | The part of the address before the `@` |

`GET /1/products?service_name=email_hosting` is documented as listing your products, with their `id`. 💬 That this `id` is the `service_mail` expected here is a guess.

## Routes in use

| Action | Request | Body | Status |
| --- | --- | --- | --- |
| List | `GET /` | | Seen |
| Create | `POST /` | `name`, `fullname`, `content` | Seen |
| Replace the HTML | `PATCH /{id}` | `content` | Documented |
| Set the defaults | `POST /set_defaults` | `default_signature_id`, `default_reply_signature_id` | Documented |
| Host an image | `POST /upload` | `image` | Seen |

Also documented, and not used: `GET`, `PUT` and `DELETE /{id}`, `PUT /{id}/verify`, and the templates shared by a whole mail service.

## Where the API departs from its documentation

### Images are bare base64

The documentation says "Base64 image content (png,jpg,jpeg,svg or gif MIME type)". A `data:` URL is refused with an error that does not name the cause:

| `image` | Answer |
| --- | --- |
| `data:image/png;base64,iVBOR…` | HTTP 500, `cannot_create_object` |
| `iVBOR…` | HTTP 201 |

The hosted file is identical to the one sent, byte for byte. It is served without authentication from `workspace.storage.infomaniak.com/signature/…`: treat an uploaded photo as public.

### `/upload` answers without the envelope

Answers are documented as `{"result": "success", "data": …}`, and the list does come that way. `/upload` returns its content bare:

```json
{"image": "https://workspace.storage.infomaniak.com/signature/…"}
```

The client accepts both forms, then checks that what it needs is there. A missing signature list is an error, not an empty mailbox: otherwise the next push would create a duplicate.

## Good to know

- **`fullname` is the sender name** that recipients see. Only `name` is documented as required, so it is easy to miss. The sender and reply-to addresses were filled in without being sent.
- **The two defaults travel together.** `set_defaults` takes one ID for new messages and one for replies, both nullable. 💬 What happens to the one you leave out is not documented, so the client always sends both, with the reply default as it was.
- **Names are not documented as unique.** emailsign finds its signature by name, `emailsign: <job>`, and stops if two match.
- **`is_forced`** is documented as a boolean on the mailbox. 💬 We read it as an administrator imposing the signature, and only print a note.

### The HTML does not come back as sent

This is what was stored for a signature created with `-push`:

| Sent | Stored |
| --- | --- |
| `aria-label` | Removed |
| `<table><tr>` | `<table><tbody><tr>` |
| `color: #1f2328` | `color: rgb(31, 35, 40)`, in places |
| Links | `rel="noopener noreferrer"` added |
| Text in `<span>` | More nested `<span>`, some with `class="size"` |

`title`, `role`, `bgcolor` and `align` are kept. That is why the stack bar carries its description in `title` as well as in `aria-label`.

💬 Whether the API or the web editor did this is not established: opening and saving a signature in the editor rewrites it too. emailsign therefore reads the signature back right after sending it, and compares links, images and colours instead of bytes.

## Errors

| HTTP | Meaning | Status |
| --- | --- | --- |
| 401 | Token wrong, expired or revoked | 💬 |
| 403 | The scope of the token does not cover the request | 💬 |
| 404 `object_not_found` | Unknown signature ID | Seen |
| 404 | Wrong service ID or mailbox name | 💬 |
| 422 `validation_failed` | A required field is missing; `error.errors` names it | Seen |
| 500 `cannot_create_object` | On `/upload`, a `data:` URL instead of bare base64 | Seen |

Error answers carry `error.code` and `error.description`.

## Still unknown

- The rate limit. The answers we inspected carried no header about it.
- Whether free addresses (ik.me, etik.com, ikmail.com) can use these routes.

## Trying a request by hand

Pass the token through standard input: as an argument, it would show in `ps` while the request runs.

```bash
printf 'header = "Authorization: Bearer %s"\n' "$IK_TOKEN" |
  curl -sS --config - "https://api.infomaniak.com/1/mail_hostings/$IK_MAIL_HOSTING/mailboxes/$IK_MAILBOX/signatures" |
  jq '.data.signatures[] | {id, name}'
```

`leakcheck` fails on a token after `Bearer`, on a token alone (80 characters, as seen), on a service ID in a URL, and on any `IK_*` value. It does not detect a mailbox name or a signature ID.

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
