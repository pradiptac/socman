# The API

Every call of the API, by area. **This file is generated** from [backend/api/openapi.yaml](backend/api/openapi.yaml): change that, or
`backend/tools/apidoc/intro.md` for the words up here, and run `make generate`. A test fails while the file is out of date.
What the product does with these calls is in [FEATURES.md](FEATURES.md).

The description in OpenAPI holds everything about each field. Any viewer for OpenAPI 3.1 shows it, for example
`npx @redocly/cli preview-docs backend/api/openapi.yaml`.

## How it works

- Everything is under `/api/v1`. Answers are `{"data": …}`, lists have `meta.next_cursor` for the next page as `?cursor=`.
- **Sign-in** is for browsers and apps of our own: cookies, and requests that come from pages of other sites are refused. There are no keys for programs of others yet.
- **Errors** are `{"error": {"code", "message", "details", "request_id"}}`. `code` stays the same, `message` is for people, `details` names fields.
- `404` also means "exists, but not for you". `409` means that something changed in the meantime: load it again.
- **Sending twice:** money, visits and everything else that must happen once need `Idempotency-Key`, any unique text. The same key with the same content gives the first answer again.
- **Changing** needs the `version` that was read, so that nobody overwrites what somebody else just wrote.
- **Too much at once** is `429` with `TOO_MANY_REQUESTS`, and `Retry-After` says for how many seconds to wait. Alarms are never refused like this.
- Money is a whole number in the smallest unit (`amount_minor`: paise). Days are `2026-04-01`, times have a zone.
- **Devices** speak a protocol of their own under `/device-gateway`: [ADR-0028](docs/decisions/ADR-0028-devices.md).

Within `/api/v1` fields are added and never change their meaning. Something that has to break becomes `/api/v2`, and the old one goes on for a release at least.

## How to read the tables

- **Send** names the fields of the body, and after a `?` those of the address. In brackets: may be left out.
- **Answer** names the schema in OpenAPI. "list" means a list of them. Without an answer there is nothing but the success.
- **Who** is the permission that is needed in the active workspace. [Which role has it](docs/architecture/rbac-matrix.md). The server also
  checks whose record it is: a resident with `finance.invoice.view` gets only their own bills.
