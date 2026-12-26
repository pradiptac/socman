"use client";

import Link from "next/link";
import { useDeferredValue, useState } from "react";

import { Badge, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call } from "@/lib/api/client";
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
        title={own ? "Your units" : "Units"}
        intro={
          own
            ? "What you own or live in."
            : `Who owns and who uses each unit of ${me.context.society_name} today.`
        }
        action={
          !own && (
            <Link href="/units/buildings" className="link">
              {may("property.unit.manage") ? "Buildings and new units" : "Buildings"}
            </Link>
          )
        }
      />
      {!own && (
        <div className="mb-4 flex flex-wrap gap-3">
          <input
            type="search"
            aria-label="Search units by number or owner"
            placeholder="Search by number or owner"
            className="control max-w-sm"
            value={typed}
            onChange={(event) => setTyped(event.target.value)}
          />
          <select
            aria-label="Building"
            className="control max-w-xs"
            value={building}
            onChange={(event) => setBuilding(event.target.value)}
          >
            <option value="">All buildings</option>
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
                  ? "No unit matches."
                  : own
                    ? "No unit is linked to you today."
                    : "There are no units yet. Start with the buildings."}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Unit</th>
                    <th scope="col">Building</th>
                    <th scope="col">Owners</th>
                    <th scope="col">Use</th>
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
                      <td data-label="Building">
                        {unit.building_name}
                        <span className="text-sm text-muted-foreground sm:block">
                          {" "}
                          {floorName(unit)}
                        </span>
                      </td>
                      <td data-label="Owners">{unit.owner_names || "Not recorded"}</td>
                      <td data-label="Use">
                        {unit.status === "retired" ? <Badge>Retired</Badge> : uses[unit.occupancy]}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={units} words="Show more units" />
          </Panel>
        )}
      </Loaded>
    </>
  );
}
