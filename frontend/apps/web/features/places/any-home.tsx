"use client";

import { SearchField } from "@/components/search-field";
import { api, call, type UnitListItem } from "@/lib/api/client";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

/** Any home of the society, for staff who act for somebody. */
export function AnyHome({
  value,
  onChange,
  error,
}: {
  value: UnitListItem | null;
  onChange: (unit: UnitListItem | null) => void;
  error?: string;
}) {
  const { societyId } = useCurrent();
  return (
    <SearchField
      label={t("Home")}
      placeholder={t("Unit number or owner")}
      list={t("Units found")}
      another={t("Choose another unit")}
      error={error}
      queryKey={["unit-search", societyId]}
      search={async (search) =>
        (
          await call(
            api.GET("/societies/{societyId}/units", {
              params: { path: { societyId }, query: { search } },
            }),
          )
        ).data
      }
      describe={(found) => [found.code, found.building_name]}
      value={value}
      onChange={onChange}
    />
  );
}
