# ADR-0026: Messages to devices and phones, and the society's own words

**Status:** accepted for Phase 9. It continues ADR-0012. A company for SMS and WhatsApp is not chosen yet.

## Channels

| Channel | What | For whom |
|---|---|---|
| App | Everything | Everyone it concerns |
| Email | Everything but what a person turned off | As in ADR-0012. Emergencies always |
| Device (web push) | Everything, or only what is urgent | Who turned it on, for that browser |
| SMS or WhatsApp | Only what is urgent | Who agreed, in a society that turned it on |

**Urgent** is a visitor who waits, a notice marked as an emergency, and a bill 30 days late. The module that announces says so.

- **A delivery for each person and channel**, with its own event and its own attempts. A failure in one touches neither the others nor the
  bill or visitor behind it. Sending again never makes a second message in the app.
- **Two kinds of failure.** An address that refuses is final and shows at once. A service that does not answer is tried again with
  growing pauses, and shows when that was given up. The office sees both under "Delivery" for 30 days, with the person and the topic but not the
  text, and can send them again.
- **Asked again at each attempt:** whether the person still belongs here, still wants it, and whether the subject still matters.

## Devices

- The standard of browsers, without a company in between and without cost. The keys of our server follow from `ENCRYPTION_KEY`.
- **A device lasts as long as the sign-in.** Signing out ends it. When another person signs in with the same browser, it becomes theirs.
- The server sends only to the known services of the browsers. The address comes from the browser, and anything else would let people make our
  server call where they like.
- What shows on a locked screen is the title and no more. The link inside opens after the sign-in.

## Phones

- **A person agrees by entering a code** that was sent to the number. Until then nothing else goes there. The code works for 15 minutes and 5
  attempts, at most 5 codes a day, and only its keyed hash is stored.
- The number is encrypted, shows only its last 4 digits, and is deleted when the person stops. It is for one society, because each pays for
  its own messages.
- **No company was chosen**, so the only adapter is a simulator that puts messages into the mailbox for tests. Production refuses it. Without a
  provider the society cannot turn the channel on, and nobody is told that something was sent. A provider needs one adapter for
  `message.Sender`. In India, SMS texts also have to be registered beforehand; the provider's rules decide how our wording fits.
- Reports of a provider that a message reached the phone, or did not, come with that provider.

## The society's own words

- For bills, reminders and notices. **Messages about sign-in and security are fixed**, so that people can recognise a false one.
- Places such as `{unit}` are filled in at once, so that a value never acts as a place. Amounts and names are not offered: an email or an SMS
  can be read by others.
- A society can go back to the usual words, and the audit trail records that they changed.
