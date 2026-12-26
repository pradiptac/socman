# The API

`backend/api/openapi.yaml` describes every endpoint: what goes in, what comes out, who may call it (`x-access`, `x-permission`). It is the source for the types of the web app, and a test compares it with
the program in both directions. Any viewer for OpenAPI 3.1 shows it, for example `npx @redocly/cli preview-docs backend/api/openapi.yaml`.

- Everything is under `/api/v1`. Answers are `{"data": …}`, lists have `meta.next_cursor` for the next page as `?cursor=`.
- **Sign-in** is for browsers of our own app: cookies, and requests that come from pages of other sites are refused. There are no keys for programs of others yet.
- **Errors** are `{"error": {"code", "message", "details", "request_id"}}`. `code` stays the same, `message` is for people, `details` names fields.
- `404` also means "exists, but not for you". `409` means that something changed in the meantime: load it again.
- **Sending twice:** money, visits and everything else that must happen once need `Idempotency-Key`, any unique text. The same key with the same content gives the first answer again.
- **Changing** needs the `version` that was read, so that nobody overwrites what somebody else just wrote.
- Money is a whole number in the smallest unit (`amount_minor`: paise). Days are `2026-04-01`, times have a zone.
- **Devices** speak a protocol of their own under `/device-gateway`: [ADR-0028](../decisions/ADR-0028-devices.md).

Within `/api/v1` fields are added and never change their meaning. Something that has to break becomes `/api/v2`, and the old one goes on for a release at least.
