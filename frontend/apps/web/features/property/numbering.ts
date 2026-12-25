export type Pattern = { prefix: string; first: number; last: number; perFloor: number };

/** The usual way to number a tower: floor and position, so A-101 to A-104, then A-201 and so on. */
export function numberUnits({ prefix, first, last, perFloor }: Pattern) {
  const units: { code: string; floor_number: number }[] = [];
  for (let floor = first; floor <= last; floor++) {
    for (let position = 1; position <= perFloor; position++) {
      const number = floor * 100 + position;
      units.push({ code: prefix + String(number).padStart(3, "0"), floor_number: floor });
    }
  }
  return units;
}
