"use client";

import Link from "next/link";
import { useDeferredValue, useState } from "react";

import { Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";

export function Neighbours() {
  const { societyId } = useCurrent();
  const [typed, setTyped] = useState("");
  const search = useDeferredValue(typed.trim());
  const neighbours = usePages(["directory", societyId, search], (cursor) =>
    call(
      api.GET("/societies/{societyId}/directory", {
        params: { path: { societyId }, query: { search, cursor } },
      }),
    ),
  );
  return (
    <>
      <PageHeader
        title="Neighbours"
        intro={
          <>
            Residents who chose to be listed, with what they share.{" "}
            <Link href="/my-details" className="link">
              Choose what they see of you
            </Link>
          </>
        }
      />
      <input
        type="search"
        aria-label="Search neighbours by name or unit"
        placeholder="Search by name or unit"
        className="control mb-4 max-w-sm"
        value={typed}
        onChange={(event) => setTyped(event.target.value)}
      />
      <Loaded query={neighbours}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{search ? "Nobody matches this search." : "Nobody is listed yet."}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Name</th>
                    <th scope="col">Unit</th>
                    <th scope="col">Contact</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((neighbour) => (
                    <tr key={neighbour.id}>
                      <td className="font-semibold">{neighbour.display_name}</td>
                      <td data-label="Unit">{neighbour.units}</td>
                      <td data-label="Contact" className="break-all">
                        {neighbour.phone && (
                          <a
                            href={`tel:${neighbour.phone.replace(/\s/g, "")}`}
                            className="link sm:mr-4"
                          >
                            {neighbour.phone}
                          </a>
                        )}{" "}
                        {neighbour.email && (
                          <a href={`mailto:${neighbour.email}`} className="link inline-block">
                            {neighbour.email}
                          </a>
                        )}
                        {!neighbour.phone && !neighbour.email && "Not shared"}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={neighbours} words="Show more neighbours" />
          </Panel>
        )}
      </Loaded>
    </>
  );
}
