"use client";

import Link from "next/link";
import { useDeferredValue, useState } from "react";

import { Badge, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { t } from "@/lib/language";
import { onlyResident } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";

import { useBuildings } from "./use-buildings";
import { floorName, unitTypes, uses } from "./words";

export function Units() {
  const { me, may, societyId } = useCurrent();
  const own = onlyResident(me);
  const [typed, setTyped] = useState("");
  const [building, setBuilding] = useState("");
  const search = useDeferredValue(typed.trim());
  const buildings = useBuildings(!own);
  const units = usePages(["units", societyId, search, building], (cursor) =>
    call(
      api.GET("/societies/{societyId}/units", {
        params: {
          path: { societyId },
          query: { search, building_id: building || undefined, cursor },
        },
      }),
    ),
  );
  return (
    <>
      <PageHeader
        title={own ? t("Your units") : t("Units")}
        intro={
          own
            ? t("What you own or live in.")
            : t("Who owns and who uses each unit of {society_name} today.", {
                society_name: me.context.society_name,
              })
        }
        action={
          !own && (
            <Link href="/units/buildings" className="link">
              {may("property.unit.manage") ? t("Buildings and new units") : t("Buildings")}
            </Link>
          )
        }
      />
      {!own && (
        <div className="mb-4 flex flex-wrap gap-3">
          <input
            type="search"
            aria-label={t("Search units by number or owner")}
            placeholder={t("Search by number or owner")}
            className="control max-w-sm"
            value={typed}
            onChange={(event) => setTyped(event.target.value)}
          />
          <select
            aria-label={t("Building")}
            className="control max-w-xs"
            value={building}
            onChange={(event) => setBuilding(event.target.value)}
          >
            <option value="">{t("All buildings")}</option>
            {buildings.data?.map((b) => (
              <option key={b.id} value={b.id}>
                {b.name}
              </option>
            ))}
          </select>
        </div>
      )}
      <Loaded query={units}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {search || building
                  ? t("No unit matches.")
                  : own
                    ? t("No unit is linked to you today.")
                    : t("There are no units yet. Start with the buildings.")}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Unit")}</th>
                    <th scope="col">{t("Building")}</th>
                    <th scope="col">{t("Owners")}</th>
                    <th scope="col">{t("Use")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((unit) => (
                    <tr key={unit.id}>
                      <td>
                        <Link href={`/units/${unit.id}`} className="link">
                          {unit.code}
                        </Link>
                        <p className="text-sm text-muted-foreground">{unitTypes[unit.unit_type]}</p>
                      </td>
                      <td data-label={t("Building")}>
                        {unit.building_name}
                        <span className="text-sm text-muted-foreground sm:block">
                          {" "}
                          {floorName(unit)}
                        </span>
                      </td>
                      <td data-label={t("Owners")}>{unit.owner_names || t("Not recorded")}</td>
                      <td data-label={t("Use")}>
                        {unit.status === "retired" ? (
                          <Badge>{t("Retired")}</Badge>
                        ) : (
                          uses[unit.occupancy]
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={units} words={t("Show more units")} />
          </Panel>
        )}
      </Loaded>
    </>
  );
}
