type Named = { name: string; stays?: boolean };

/**
 * The parts in the order that the person chose. Parts that came later, or that they could not open when they chose,
 * follow in their usual order. What they hid is not shown, unless it has to stay.
 */
export function arrange<P extends Named>(
  parts: P[],
  own?: { parts: string[]; hidden: string[] },
): { part: P; shown: boolean }[] {
  const order = own?.parts ?? [];
  const place = (part: P) => {
    const at = order.indexOf(part.name);
    return at < 0 ? order.length : at;
  };
  return [...parts]
    .sort((a, b) => place(a) - place(b))
    .map((part) => ({ part, shown: !!part.stays || !own?.hidden.includes(part.name) }));
}
