import type { UnitAmount } from "@/lib/api/client";
import { minorUnits } from "@/lib/forms";
import { typedMoney } from "@/lib/format";
import { t } from "@/lib/language";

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
      return t("Line {i} needs a unit and an amount above zero, such as A-101 500.", { i: i + 1 });
    }
    const id = ids.get(code.toLowerCase());
    if (!id) return t("Line {i}: there is no unit {code} in use.", { i: i + 1, code });
    if (seen.has(id)) return t("Line {i}: {code} is there twice.", { i: i + 1, code });
    seen.add(id);
    units.push({ unit_id: id, amount_minor: minor });
  }
  return units.length ? units : t("Enter at least one unit.");
}

export const writeUnitAmounts = (units: UnitAmount[], currency: string) =>
  units
    .map((unit) => `${unit.unit_code ?? ""} ${typedMoney(unit.amount_minor, currency)}`)
    .join("\n");
