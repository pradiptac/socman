import { ApiError, api, call } from "@/lib/api/client";
import { t } from "@/lib/language";
import { readUnitAmounts } from "@/lib/unit-amounts";

export const unitAmountsHint = () =>
  t(
    "One unit on each line, then its amount, such as A-101 500. You can paste two columns of a spreadsheet.",
  );

/** Turns the lines of the field `units` into units and amounts, or reports what is wrong at that field. */
export async function unitAmounts(societyId: string, typed: string, currency: string) {
  const ids = new Map<string, string>();
  let cursor: string | undefined;
  do {
    const page = await call(
      api.GET("/societies/{societyId}/units", {
        params: { path: { societyId }, query: { limit: 200, cursor } },
      }),
    );
    for (const unit of page.data) {
      if (unit.status === "active") ids.set(unit.code.toLowerCase(), unit.id);
    }
    cursor = page.meta.next_cursor;
  } while (cursor);
  const units = readUnitAmounts(typed, ids, currency);
  if (typeof units === "string") {
    throw new ApiError(422, "VALIDATION_FAILED", units, [{ field: "units", message: units }]);
  }
  return units;
}
