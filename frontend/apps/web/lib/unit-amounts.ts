import type { UnitAmount } from "@/lib/api/client";
import { minorUnits } from "@/lib/forms";
import { typedMoney } from "@/lib/format";

/**
 * Reads one unit and its amount from each line, as typed or as pasted from a spreadsheet. `ids` holds the
 * units of the society by their number in lower case. Returns what is wrong as a sentence.
 */
export function readUnitAmounts(
  typed: string,
  ids: Map<string, string>,
  currency: string,
): UnitAmount[] | string {
  const units: UnitAmount[] = [];
  const seen = new Set<string>();
  for (const [i, line] of typed.split("\n").entries()) {
    if (!line.trim()) continue;
    const [, code = "", amount = ""] = line.trim().match(/^(.+?)[\s;:]+([\d,.]+)$/) ?? [];
    const minor = minorUnits(amount, currency);
    if (!code || !minor) {
      return `Line ${i + 1} needs a unit and an amount above zero, such as A-101 500.`;
    }
    const id = ids.get(code.toLowerCase());
    if (!id) return `Line ${i + 1}: there is no unit ${code} in use.`;
    if (seen.has(id)) return `Line ${i + 1}: ${code} is there twice.`;
    seen.add(id);
    units.push({ unit_id: id, amount_minor: minor });
  }
  return units.length ? units : "Enter at least one unit.";
}

export const writeUnitAmounts = (units: UnitAmount[], currency: string) =>
  units
    .map((unit) => `${unit.unit_code ?? ""} ${typedMoney(unit.amount_minor, currency)}`)
    .join("\n");
