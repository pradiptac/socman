"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";

import { Badge, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { formatDay, today } from "@/lib/format";
import { useCurrent } from "@/lib/session";

import { ending } from "./agreements";

/** Every home that is let, for the office: which agreement is missing, and which ends soon. */
export function RentedHomes() {
  const { societyId } = useCurrent();
  const [only, setOnly] = useState(false);
  const homes = useQuery({
    queryKey: ["rental-agreements", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/rental-agreements", { params: { path: { societyId } } }),
        )
      ).data,
  });
  return (
    <>
      <PageHeader
        title="Rental agreements"
        intro="Homes that are let today. The office, the owner and the tenant hear of it 60 and 15 days before an agreement ends. Open a home to enter its agreement."
      />
      <Loaded query={homes}>
        {(rows) => {
          const open = rows.filter((home) => !home.ends_on || ending(home.ends_on) !== null);
          const shown = only ? open : rows;
          return (
            <>
              <label className="mb-4 flex min-h-8 items-center gap-2">
                <input
                  type="checkbox"
                  className="size-5 accent-primary"
                  checked={only}
                  onChange={(event) => setOnly(event.target.checked)}
                />
                Only those without an agreement or whose agreement ends within 60 days (
                {open.length})
              </label>
              <Panel>
                {shown.length === 0 ? (
                  <Empty>
                    {rows.length === 0
                      ? "No home is let at the moment."
                      : "Nothing needs to be done."}
                  </Empty>
                ) : (
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">Unit</th>
                        <th scope="col">Tenant</th>
                        <th scope="col">Agreement until</th>
                        <th scope="col">Signed copy</th>
                      </tr>
                    </thead>
                    <tbody>
                      {shown.map((home) => (
                        <tr key={home.unit_id}>
                          <td>
                            <Link href={`/units/${home.unit_id}`} className="link">
                              {home.unit_code}
                            </Link>
                          </td>
                          <td data-label="Tenant">{home.tenant_name || "Not recorded"}</td>
                          <td data-label="Agreement until">
                            {home.ends_on ? (
                              <>
                                {formatDay(home.ends_on)} <Ending on={home.ends_on} />
                              </>
                            ) : (
                              <Badge attention>None entered</Badge>
                            )}
                          </td>
                          <td data-label="Signed copy">
                            {home.agreement_id ? (home.has_file ? "Yes" : "Missing") : ""}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </Panel>
            </>
          );
        }}
      </Loaded>
    </>
  );
}

function Ending({ on }: { on: string }) {
  if (ending(on) === null) return null;
  return <Badge attention>{on < today() ? "Over" : "Ends soon"}</Badge>;
}
