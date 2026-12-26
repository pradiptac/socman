"use client";

import { SearchField } from "@/components/search-field";
import { api, call, type GateUnit } from "@/lib/api/client";
import { t } from "@/lib/language";

/** Finds the unit that someone wants to go to, by its number or by a name. */
export function UnitField({
  gateId,
  label = t("Going to"),
  ...field
}: {
  gateId: string;
  label?: string;
  error?: string;
  value: GateUnit | null;
  onChange: (unit: GateUnit | null) => void;
}) {
  return (
    <SearchField
      {...field}
      label={label}
      placeholder={t("Unit number or name")}
      list={t("Units found")}
      another={t("Choose another unit")}
      queryKey={["gate-units", gateId]}
      search={async (search) =>
        (
          await call(
            api.GET("/gates/{gateId}/units", { params: { path: { gateId }, query: { search } } }),
          )
        ).data
      }
      describe={(unit) => [unit.code, unit.host_names || t("Nobody recorded"), unit.building_name]}
    />
  );
}
