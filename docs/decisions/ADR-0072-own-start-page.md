# ADR-0072: Everybody arranges their own start page

**Status:** accepted. Extends [ADR-0041](ADR-0041-look-and-ways-around.md).

- **We store names of parts, in an order, and those that are hidden.** The web knows what they are. A name gives access to nothing: a part shows only
  if the role may open what is behind it, and the API decides about its content as before.
- **Three things cannot be hidden:** the button for an emergency, visitors who wait at the gate, and "For you", which holds what waits for an answer. The first two stay on top.
- **It counts for one person in one society.** Each society, and each person, has a usual order until somebody changes it.
- **New parts come last** for those who have an order of their own, so that nothing moves by itself.
