"use client";

import { SearchField } from "@/components/search-field";
import { api, call } from "@/lib/api/client";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

export type PickedUnit = { id: string; code: string; owner_names?: string };

/** Finds a unit by its number or by the name of an owner. */
export function UnitPicker(field: {
  label?: string;
  error?: string;
  value: PickedUnit | null;
  onChange: (unit: PickedUnit | null) => void;
}) {
  const { societyId } = useCurrent();
  return (
    <SearchField
      {...field}
      label={field.label ?? t("Unit")}
      placeholder={t("Unit number or name of the owner")}
      list={t("Units found")}
      another={t("Choose another unit")}
      queryKey={["unit-search", societyId]}
      search={async (search): Promise<PickedUnit[]> =>
        (
          await call(
            api.GET("/societies/{societyId}/units", {
              params: { path: { societyId }, query: { search, limit: 20 } },
            }),
          )
        ).data
      }
      describe={(unit) => [unit.code, unit.owner_names || null]}
    />
  );
}
