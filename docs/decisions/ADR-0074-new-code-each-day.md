# ADR-0074: A new code each day

**Status:** accepted. Extends [ADR-0014](ADR-0014-gate.md) and [ADR-0015](ADR-0015-offline-gate.md).

- **For passes with several visits, if the home wants it.** The visitor needs internet to see the code, and many do not have it at a gate.
- **The link is no code.** It opens a page and no gate. Who has the link can still see each code: a picture of a code is useless on the next day, a link that was passed on is not.
  The page says so, and the home can make a new link.
- **Codes are worked out from our key, the pass and the day.** So we can show one again and keep only its hash, as with all codes.
- **A day is one of the society.** The code of yesterday no longer lets anybody in, but can still be scanned when they leave, also at a gate without internet. The page shows a code for as long as
  they are inside, even when nobody expects them any more.
- **Gates without internet** get the codes of the days for which they prepare themselves, and know on which day each one counts.
- **A code of another day is told apart from a wrong one,** so that the guard can say “open the link again”.
- **The address holds the secret after the `#`,** and the public endpoint is limited like the others.
