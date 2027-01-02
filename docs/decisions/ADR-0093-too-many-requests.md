# ADR-0093: Too many requests at once

**Status:** accepted by the owner.

- **One person may send 600 requests a minute, one address 6,000.** Somebody at a screen sends a few dozen. A whole society can share one address behind its router or a mobile network, so that limit is ten times as high. Both can be set, and zero turns one off ([deployment](../operations/deployment.md)).
- **Who is above it waits some seconds** and reads so. Nothing is blocked for longer, and no account is locked.
- **Alarms are never held up**, neither raising nor answering one.
- **Signing in, codes and public pages keep their own, much lower limits.** Those are against guessing; this one is against a program that runs wild.
- **Each process counts in its own memory**, and forgets on a restart. Asking Redis for every request would make each of them slower, and a fault there would stop everything. With two processes the real limit is up to twice as high.
- **Private addresses are not counted**, because they are our own web server or a proxy that nobody named. So `TRUSTED_PROXIES` has to be right for the limit by address to work.

Known limit: this does not stop an attack by many computers. That is for the hosting company or a service in front of it.
