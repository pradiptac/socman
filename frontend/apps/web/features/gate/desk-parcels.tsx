"use client";

import { useState } from "react";
import { z } from "zod";

import { FormDialog, Input, ReasonDialog } from "@/components/forms";
import { Button, Empty, Loaded, LoadMore, Panel, Section } from "@/components/ui";
import { api, call, type GateUnit, type Parcel } from "@/lib/api/client";
import { chosen, optionalText, text } from "@/lib/forms";
import { say, t } from "@/lib/language";
import { usePages } from "@/lib/use-pages";

import { UnitField } from "./unit-field";
import { atTime } from "./words";

export type ParcelOpen = { name: "take-in" } | { name: "hand-over" | "return"; parcel: Parcel };

export function ParcelsHere({
  gateId,
  onShow,
}: {
  gateId: string;
  onShow: (name: "hand-over" | "return", parcel: Parcel) => void;
}) {
  const parcels = usePages(["parcels", gateId], (cursor) =>
    call(api.GET("/gates/{gateId}/parcels", { params: { path: { gateId }, query: { cursor } } })),
  );
  return (
    <Section title={t("Parcels at this gate")}>
      <Loaded query={parcels}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("No parcels are waiting.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((parcel) => (
                  <li
                    key={parcel.id}
                    className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3"
                  >
                    <div>
                      <p className="text-lg font-semibold">{parcel.unit_code}</p>
                      <p>{[parcel.carrier, parcel.description].filter(Boolean).join(", ")}</p>
                      <p className="text-sm text-muted-foreground">
                        {t("Arrived {value}{has_code}", {
                          value: atTime(parcel.received_at),
                          has_code: parcel.has_code && t(", only against the code"),
                        })}
                      </p>
                    </div>
                    <div className="flex flex-wrap gap-3">
                      <Button onClick={() => onShow("hand-over", parcel)}>
                        {t("Hand over")}
                        <span className="sr-only">
                          {" "}
                          {t("the parcel for {unit_code}", { unit_code: parcel.unit_code })}
                        </span>
                      </Button>
                      <Button variant="quiet" onClick={() => onShow("return", parcel)}>
                        {t("Give back")}
                        <span className="sr-only">
                          {" "}
                          {t("the parcel for {unit_code}", { unit_code: parcel.unit_code })}
                        </span>
                      </Button>
                    </div>
                  </li>
                ))}
              </ul>
            )}
            <LoadMore query={parcels} words={t("Show more parcels")} />
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

const newParcel = z.object({
  unit_id: chosen(say("Choose a unit.")),
  carrier: text(80),
  description: optionalText(200),
});
const handover = z.object({ to: text(200), code: optionalText(20) });

export function ParcelDialog({
  gateId,
  open,
  onClose,
  onDone,
}: {
  gateId: string;
  open: ParcelOpen;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const [unit, setUnit] = useState<GateUnit | null>(null);
  switch (open.name) {
    case "take-in":
      return (
        <FormDialog
          title={t("Take in a parcel")}
          schema={newParcel}
          defaults={{ unit_id: "", carrier: "", description: "" }}
          save={t("Take in parcel")}
          onClose={onClose}
          onSave={async (body, key) => {
            await call(
              api.POST("/gates/{gateId}/parcels", {
                params: { path: { gateId }, header: { "Idempotency-Key": key } },
                body,
              }),
            );
            await onDone(
              t("The parcel for {code} is here. The household has been told.", {
                code: unit!.code,
              }),
            );
          }}
        >
          {(form) => (
            <>
              <UnitField
                gateId={gateId}
                error={form.formState.errors.unit_id?.message}
                value={unit}
                onChange={(next) => {
                  setUnit(next);
                  form.setValue("unit_id", next?.id ?? "", {
                    shouldValidate: form.formState.isSubmitted,
                  });
                }}
              />
              <Input form={form} name="carrier" label={t("Delivered by")} />
              <Input form={form} name="description" label={t("What it looks like (optional)")} />
            </>
          )}
        </FormDialog>
      );
    case "hand-over":
      return (
        <FormDialog
          title={t("Parcel for {unit_code}", { unit_code: open.parcel.unit_code })}
          schema={handover}
          defaults={{ to: "", code: "" }}
          save={t("Hand over")}
          onClose={onClose}
          onSave={async (body) => {
            await call(
              api.POST("/parcels/{parcelId}/hand-over", {
                params: { path: { parcelId: open.parcel.id } },
                body,
              }),
            );
            await onDone(
              t("The parcel for {unit_code} was handed over.", {
                unit_code: open.parcel.unit_code,
              }),
            );
          }}
        >
          {(form) => (
            <>
              {open.parcel.has_code && (
                <Input
                  form={form}
                  name="code"
                  inputMode="numeric"
                  label={t("Code")}
                  hint={t("The household gave six digits to whoever collects it.")}
                />
              )}
              <Input form={form} name="to" label={t("Who takes it")} />
            </>
          )}
        </FormDialog>
      );
    case "return":
      return (
        <ReasonDialog
          title={t("Give back the parcel for {unit_code}?", { unit_code: open.parcel.unit_code })}
          confirm={t("Give back")}
          onClose={onClose}
          onSave={async (reason) => {
            await call(
              api.POST("/parcels/{parcelId}/return", {
                params: { path: { parcelId: open.parcel.id } },
                body: { reason },
              }),
            );
            await onDone(
              t("The parcel for {unit_code} went back.", { unit_code: open.parcel.unit_code }),
            );
          }}
        />
      );
  }
}
