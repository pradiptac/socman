# ADR-0042: Languages

**Status:** accepted. The owner chose Hindi first, then Kannada and Marathi. **A native speaker has to read each
translation before customers rely on it. That has not happened yet.**

- **The account decides.** Each person chooses a language, and without a choice the society's counts. A choice made on the
  sign-in page becomes the person's own. The browser remembers the last one in a cookie, for the pages before the sign-in.
- **English stays in the code, and is the key.** `t("{name} is invited.", { name })` reads as before. The words are in
  `frontend/apps/web/words/*.json` for screens and `backend/internal/platform/language/words/*.json` for messages, emails
  and errors. A text without a translation shows in English. Tests compare the code of the web client with its dictionaries.
- **What people write is never translated:** notices, names, and the society's own wording of messages.
- **A page waits for its words**, so that it does not begin in English and jump. Files of words load once and stay in the
  browser. The page for a gate without a connection keeps them with it.
- **The server writes English and translates at the end**, when it knows the reader: by the account for emails and push,
  by the request (`Accept-Language`) for lists and errors. The database therefore holds each message once.
- **SMS and WhatsApp stay English.** Providers send only wordings that were registered with them, each language apart.
- **Digits are 0 to 9** in every language, as on doors, plates and bills. Amounts are grouped as in India.
- **Another font family of the same kind** (Anek) draws each script. A browser loads only the one it needs.

## The office: English and Hindi

Added in Phase 25, as the owner decided. Screens that only the office opens need a translation into Hindi and no other language. They are listed in `frontend/apps/web/words/office.ts`. **Everything that is not in this list needs all
languages**, so a forgotten new screen fails the test and not the reader. Who reads Kannada or Marathi sees these screens in English.

Since Phase 27 the files of reports, the roster and the copy of one's own data follow the language of the reader, and the screens name rights in their language.

Still English for everybody: the tables for bringing in lists, names of accounts in a new book, the poster for the gate, the draft of the privacy page, and the names of the roles.

## Adding a language

The database check, `language.All`, `lib/language.tsx`, a dictionary in both places, the font, and a person who reads it all.
