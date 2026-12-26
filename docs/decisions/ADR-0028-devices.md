# ADR-0028: Devices at the gates and in the office

**Status:** accepted for Phase 10 (owner approved). No make of device is chosen yet.

QR readers, card readers, barriers and attendance machines help the people who work here. They also stand outside, belong to
other companies' designs, and break. So they get their own narrow door, and nothing waits for them.

## How a device talks to us

- **It calls us, over https. We never call it.** Nothing has to be opened in the router of a society, and no address of a device is stored.
- **Two endpoints and no more:** `POST /device-gateway/pair` once, and `POST /device-gateway/exchange` from then on. In one exchange a
  device sends what it noticed and what came of its orders, and gets answers and new orders. It cannot ask for data, and never reaches the
  database.
- **Each device has its own key.** The office adds it and gets a code that works once, for an hour. The device makes a P-256 key, sends the public
  half with the code, and gets our public key. After that each message is signed, in both directions, so a false server cannot open a barrier.
- **Removing a device ends it at once.** The key is looked up at every exchange. A new code replaces a device under the same name; the old one
  works until the new one is connected.
- An unknown device, a removed one and a false signature get the same answer.

## Nothing happens twice

| What | How |
|---|---|
| A reading that is sent again | It has an ID from the device. The same ID gets the same answer, and nothing else happens |
| An old message that someone recorded | It names its time and is refused after 5 minutes. Within them it is only a repetition |
| An order | It has an ID, is sent until the device answers, and the device carries out each ID once. It ends after 15 seconds, so a barrier never opens for a car that has gone |
| A button pressed twice | The idempotency key of the app |

## When something fails

- **A device never blocks a gate.** The guard's screen says that a barrier does not answer and to open it by hand. Everything else there works
  as in ADR-0014 and ADR-0015.
- **Each reading is a transaction of its own.** If one fails, nothing of it stays, the device is told to try again, and the others count.
- A device that sends too much is slowed down, by itself. One that says it has a fault, or is silent for 10 minutes, shows so in the list. The security supervisor
  hears about those at the gates and the staff manager about attendance machines; if a society has nobody in that role, the administrator does. Each hears at most
  once an hour about the same device, and when it answers again.
- An order that was not carried out is kept with the reason.

## Makes of device

An adapter translates between a device and four plain readings (a code, a card, a plate, a staff number) and one order (open). It has
no access to the database and decides nothing; rules, rights and records are the same whatever the make. So far there is one, `standard`, for devices
or small programs beside them that speak our format. A chosen make needs one more file in `internal/integration/adapter`, and a program on site if the device
cannot call an https address by itself.

`backend/tools/device-simulator` speaks the standard format, with a real key and real signatures. The tests use it as they would use a device.

## What each kind may do

| Kind | May | Never |
|---|---|---|
| QR reader, card reader | Let in who has a valid pass or card, and open one named barrier (ADR-0029) | Decide about anyone else |
| Barrier | Open when told | Be closed from here: it closes by itself, with its own safety sensors |
| Attendance machine | Send a staff number, a time, and in or out | Send a fingerprint or a face. There is no field for one |
| Number plate camera | Tell the guard about a registered vehicle or an expected visitor | Open anything. An unknown plate is not stored |
| Camera | Be named in an incident, with a time | Send pictures. Recordings stay in the camera system |
| Sensor | Note something, and raise an alarm | |

**Limits.** An open barrier waits for the next exchange, so the server holds a barrier's request open for up to 15 seconds and looks for orders
every 400 ms. That is one short query for each barrier and look, which is fine for hundreds of barriers and not for many thousands. Changing
`ENCRYPTION_KEY` changes our own key and the hashes of cards: all devices have to be connected again and all cards given out again.
