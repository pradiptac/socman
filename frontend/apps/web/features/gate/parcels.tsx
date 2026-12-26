"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import {
  Badge,
  Button,
  Dialog,
  Empty,
  FormError,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
} from "@/components/ui";
import { api, call, errorMessage, type Parcel } from "@/lib/api/client";
import { t } from "@/lib/language";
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
  const { me, may } = useCurrent();
  const [chosen, setChosen] = useState<Parcel>();
  const parcels = useParcels();
  return (
    <>
      <PageHeader
        title={t("Parcels")}
        intro={
          onlyResident(me)
            ? t("What the gate took in for you. Collect it there and tell the guard your name.")
            : t("What the gates took in for residents.")
        }
      />
      <Loaded query={parcels}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("No parcels have arrived.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Parcel")}</th>
                    <th scope="col">{t("Unit")}</th>
                    <th scope="col">{t("Arrived")}</th>
                    <th scope="col">{t("Where it is")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((parcel) => (
                    <tr key={parcel.id}>
                      <td>
                        <span className="font-semibold">{parcel.carrier}</span>
                        {parcel.description && (
                          <p className="text-sm text-muted-foreground">{parcel.description}</p>
                        )}
                      </td>
                      <td data-label={t("Unit")}>{parcel.unit_code}</td>
                      <td data-label={t("Arrived")}>{atTime(parcel.received_at)}</td>
                      <td data-label={t("Where it is")}>
                        {parcel.status === "at_gate" ? (
                          <>
                            <Badge attention>{parcel.gate_name}</Badge>
                            {parcel.has_code && (
                              <p className="text-sm text-muted-foreground">
                                {t("Only against the code")}
                              </p>
                            )}
                            {may("security.parcel.claim") && (
                              <p>
                                <Button variant="quiet" onClick={() => setChosen(parcel)}>
                                  {parcel.has_code ? t("Make a new code") : t("Make a code")}
                                  <span className="sr-only">
                                    {" "}
                                    {t("for {carrier}", { carrier: parcel.carrier })}
                                  </span>
                                </Button>
                              </p>
                            )}
                          </>
                        ) : (
                          <>
                            {parcelStatus[parcel.status]}, {atTime(parcel.closed_at!)}
                            <p className="text-sm text-muted-foreground">{parcel.closing_note}</p>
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
      {chosen && <ParcelCode parcel={chosen} onClose={() => setChosen(undefined)} />}
    </>
  );
}

/** For whoever sends somebody else to collect a parcel. */
function ParcelCode({ parcel, onClose }: { parcel: Parcel; onClose: () => void }) {
  const client = useQueryClient();
  const make = useMutation({
    mutationFn: async () =>
      (
        await call(
          api.POST("/parcels/{parcelId}/code", { params: { path: { parcelId: parcel.id } } }),
        )
      ).data,
    onSuccess: () => client.invalidateQueries({ queryKey: ["parcels"] }),
  });
  return (
    <Dialog title={t("Code for {carrier}", { carrier: parcel.carrier })} onClose={onClose}>
      <div className="space-y-4">
        {make.data ? (
          <>
            <Notice tone="warning">
              {t("This code is shown only now. If it gets lost, you can make a new one.")}
            </Notice>
            <p className="text-4xl font-bold tracking-wide">
              {make.data.code.replace(/^(\d{3})/, "$1 ")}
            </p>
            <p>{t("Give it to whoever collects the parcel. They tell it to the guard.")}</p>
          </>
        ) : (
          <p>
            {t(
              "With a code, the guard gives the parcel only to somebody who knows it{has_code}. You need it too when you collect the parcel yourself.",
              { has_code: parcel.has_code && t(". The earlier code stops working") },
            )}
          </p>
        )}
        <FormError message={make.error ? errorMessage(make.error) : undefined} />
      </div>
      <div className="mt-6 flex flex-wrap justify-end gap-3">
        <Button onClick={onClose}>{make.data ? t("Done") : t("Cancel")}</Button>
        {!make.data && (
          <Button variant="primary" busy={make.isPending} onClick={() => make.mutate()}>
            {t("Make a code")}
          </Button>
        )}
      </div>
    </Dialog>
  );
}
