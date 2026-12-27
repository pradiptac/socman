# ADR-0041: The look, and the ways around

**Status:** accepted; colours, letters and the plate changed by [ADR-0063](ADR-0063-the-green-look.md). The owner asked for a design after [ReUI](https://reui.io/components),
[shadcn](https://www.shadcn.io/ui) and [React Bits](https://reactbits.dev).

- **The colours and sizes have the names of shadcn/ui** (`primary`, `muted`, `card`, `border`, …) in `app/globals.css`.
  Parts of shadcn/ui and ReUI therefore fit in as they are. `warning`, `*-soft` and `primary-deep` are ours.
- **The parts are ours, in `components/`.** They follow those libraries in form and keep what our screens already
  relied on: labels tied to fields, errors read aloud, native dialogs that give the focus back.
- **No part may bring its own `<style>`.** The security policy refuses it. This rules out several toast and animation
  packages, and is why we wrote the few moving parts ourselves.
- **The name plate and its colours stay** (ADR-0007). They are what no library has, and they prevent mistakes.
- **One menu.** On a wide screen it is a column in groups. On a phone it is a page of tiles over the content. A bar at
  the bottom of a phone holds the four screens that a role opens most. The search finds every screen by its name,
  also those behind an entry of the menu.
- **From React Bits we took three ideas:** the windows on the sign-in page (Dot Grid), figures that run to a new value
  (Count Up) and the light on the quick actions (Spotlight Card). Nothing else moves by itself: the app is for work,
  also on cheap phones. For those who prefer less motion, nothing moves at all.

## Licences

shadcn/ui and ReUI are under the MIT licence. React Bits is MIT with the Commons Clause: it may be part of a product
that is sold, but its components may not be sold as components. We copied no file from any of them. If that changes,
its copyright notice comes along. From shadcn.io, which needs an account, nothing was taken.

## Not done

A dark mode. The names of the colours allow it now, but every screen would have to be checked a second time.
