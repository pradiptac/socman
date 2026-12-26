"use client";

import { SearchField } from "@/components/search-field";
import { api, call, type GateUnit } from "@/lib/api/client";

/** Finds the unit that someone wants to go to, by its number or by a name. */
export function UnitField({
  gateId,
  label = "Going to",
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
      placeholder="Unit number or name"
      list="Units found"
      another="Choose another unit"
      queryKey={["gate-units", gateId]}
      search={async (search) =>
        (
          await call(
            api.GET("/gates/{gateId}/units", { params: { path: { gateId }, query: { search } } }),
          )
        ).data
      }
      describe={(unit) => [unit.code, unit.host_names || "Nobody recorded", unit.building_name]}
    />
  );
}
