# ADR-0059: Apps for phones

**Status:** accepted for Phase 20 (owner approved). It continues ADR-0007 and ADR-0026.

People look for us in the store of their phone, and a phone that sleeps wakes up for an app sooner than for a browser. The screens
themselves already work on a phone, in four languages, with their tests.

- **An app around the web screens**, made with Expo in `frontend/apps/mobile`. Whatever changes on the web is in the app at once, without a new
  version in a store. A second set of screens would double the work and the mistakes.
- **One code, two apps**, for residents and for the gate. They differ in name, icon, ID, and in the lock of ADR-0060.
- **The app adds what a page cannot do:** messages through the phone, its own print and share, links in emails that open in it, a page of its own when
  there is no connection, and a reminder on the day when the sign-in ends.
- **The page asks, the app answers.** `src/bridge.ts` lists the few questions there are, and `lib/app.ts` on the web asks them. The app says
  which it knows, so an old app works with new screens and the other way round. There is no question that gives the page a file, a contact
  or a place.
- **Only our own address opens inside**, and only its pages are heard. On a very slow phone Android may start another page before the app has answered; the app then goes back. Calls, emails and payments go to other apps. `file:`, `intent:`,
  `javascript:` and `data:` go nowhere.
- **The sign-in stays in the cookies of the app**, which no script can read. On Android no backup of the phone holds them.

## Messages

- **Straight from our server to Google and Apple**, without the service of Expo or any other company in between.
- **Google and Apple can read them**, unlike those to a browser. So they hold the title, the name of the society and the screen to open, and no more.
- A phone ends with its sign-in, exactly like a browser, because it is the same table and the same rules. A token that the service no longer
  knows is removed.
- **Each person is asked on each phone**, also when the phone would allow messages by itself.
- Someone who waits at the gate wakes the phone; anything else may wait until it wakes up. The two are separate settings on the phone.

## Limits

- **An app belongs to one address.** A customer with a separate installation needs an app of its own, or uses the browser.
- Without a connection there is what the web keeps: the gate of ADR-0015, and a page that says so.
- **Apple may refuse an app that is a website in a frame.** Messages, camera, printing and links speak for us, but Apple decides.
- Files that our server makes for the accounts and the pay (statements, Tally) are fetched in a browser. Documents and reports open from the app.
- The ID of an app can never change after the first upload.
