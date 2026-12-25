# ADR-0015: The gate without a connection

**Status:** accepted for Phase 4 (owner approved)

A gate cannot close because the internet does. But a device that knows who is expected is worth stealing, and it can
neither ask a household nor see that a pass was cancelled a minute ago.

- **Only registered devices.** A supervisor prepares the device itself. It makes a P-256 key that the browser never gives
  out, and the server keeps the public half. Everything the device asks for or sends is signed with it, and also needs the
  session of someone who works at that gate. It gets passes only during a shift. Withdrawing a device ends both.
- **It gets only what the next four hours need:** the hash of each code, name, unit, hosts and hours of today's passes,
  and who is inside. No phone numbers and no documents. The server signs the bundle, so nobody can add a pass to it.
- **It is encrypted with a key that lasts for one shift** and cannot be read out of the browser. Ending the shift or
  signing out removes the data and the key. Data that has run out is removed when the page is next opened.
- **The page is one the application stores by itself** (`/gate/offline`, in the cache `gate-1`), with its scripts and
  without data. Other devices keep only the page of ADR-0007.
- **Only QR codes.** A million six-digit codes can be tried in a second on a stolen device, so their hashes stay on the
  server.
- **The device never speaks for a household or the server.** Its screen says that it works without a connection and that
  a pass may have been cancelled since. Anyone without a pass comes in only with a reason.
- **What happened is taken over, not judged away.** Each entry has an ID from the device, so sending it twice changes
  nothing. It keeps the time of the device, the corrected time and the time of arrival. A pass that was used twice,
  cancelled, closed or blocked, an entry outside the hours of the bundle and a clock that is more than two minutes off
  are recorded with a flag for the supervisor.

**Limits.** Two devices without a connection can both accept one single-use pass; the supervisor sees it afterwards.
Someone who holds an unlocked device during a shift can read what is on its screen, as they could on paper. Changing
`ENCRYPTION_KEY` changes the key with which the server signs, so all devices have to be prepared again.
