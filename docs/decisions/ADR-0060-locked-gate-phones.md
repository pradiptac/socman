# ADR-0060: Phones of the gate that open nothing else

**Status:** accepted for Phase 20 (owner approved)

A phone at the gate belongs to the society and lies there day and night. Films, games and private accounts on it cost attention and are a way in.

- **Android's own means for phones of a company:** the app becomes the "device owner" and keeps the phone in itself. No company for managing
  phones is needed, and nothing else has to be paid for.
- **Only on a phone that was given to the app while it was empty**, with a cable. Android allows it no later. So nobody's own phone can be locked by
  accident or by us. The app for residents does not contain the lock at all.
- **Allowed besides the app:** the phone's own dialer, camera and picture chooser, for calling a household and for photos, and the messages of the phone, for an alarm while the screen is
  off. Not: other apps, the settings, sharing, printing, and starting the phone without its apps. Before Android 11 the camera or the dialer may still open something on top of themselves.
- **The supervisor has a code** of 6 to 12 digits, chosen when the phone is locked. It opens the settings, for example for a new Wi-Fi. Back in
  the app the phone is locked again. The same code gives the phone back for good.
- **The way out is part of the app, not of the web screens.** It works without a connection and before anybody signed in, or a phone without its Wi-Fi could never be opened.
- The phone keeps only a slow hash of the code. After five wrong ones it waits five minutes. **We cannot open it.** Whoever lost the code empties the
  phone, which is also why an emptied phone is no longer locked.
- After a restart the phone opens the app by itself.

**Not chosen:** a management service, which costs for each phone and month, and can do much that we do not need. If a customer has hundreds of phones,
it can install the same app instead.

**Limits.** It keeps guards in the app; it does not stop a thief. iPhones allow this only with a service of that kind, so there is no app for the gate on
iPhone. Setting up needs a computer; doing it with a QR code is possible later.
