"use client";

import { Badge, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { onlyResident } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";

import { atTime, parcelStatus } from "./words";

export function useParcels() {
  const { societyId } = useCurrent();
  return usePages(["parcels", societyId], (cursor) =>
    call(
      api.GET("/societies/{societyId}/parcels", {
        params: { path: { societyId }, query: { cursor } },
      }),
    ),
  );
}

export function Parcels() {
  const { me } = useCurrent();
  const parcels = useParcels();
  return (
    <>
      <PageHeader
        title="Parcels"
        intro={
          onlyResident(me)
            ? "What the gate took in for you. Collect it there and tell the guard your name."
            : "What the gates took in for residents."
        }
      />
      <Loaded query={parcels}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>No parcels have arrived.</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Parcel</th>
                    <th scope="col">Unit</th>
                    <th scope="col">Arrived</th>
                    <th scope="col">Where it is</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((parcel) => (
                    <tr key={parcel.id}>
                      <td>
                        <span className="font-semibold">{parcel.carrier}</span>
                        {parcel.description && (
                          <p className="text-sm text-muted">{parcel.description}</p>
                        )}
                      </td>
                      <td data-label="Unit">{parcel.unit_code}</td>
                      <td data-label="Arrived">{atTime(parcel.received_at)}</td>
                      <td data-label="Where it is">
                        {parcel.status === "at_gate" ? (
                          <Badge attention>{parcel.gate_name}</Badge>
                        ) : (
                          <>
                            {parcelStatus[parcel.status]}, {atTime(parcel.closed_at!)}
                            <p className="text-sm text-muted">{parcel.closing_note}</p>
                          </>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={parcels} />
          </Panel>
        )}
      </Loaded>
    </>
  );
}
