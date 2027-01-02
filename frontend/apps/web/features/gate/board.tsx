"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useEffect, useState } from "react";
import { z } from "zod";

import { FormDialog, TextArea } from "@/components/forms";
import { Badge, Button, Notice } from "@/components/ui";
import { api, call, type DeskVisit, type MyShift } from "@/lib/api/client";
import { optionalText } from "@/lib/forms";
import { t, tx } from "@/lib/language";

import { clearDevice, refreshDevice, type DeviceStatus } from "./offline/sync";
import { atTime, visitPurposes } from "./words";

export type Shift = NonNullable<MyShift["shift"]>;

export const big = "min-h-14 text-lg";

export const useDesk = (gateId: string) =>
  useQuery({
    queryKey: ["desk", gateId],
    queryFn: async () =>
      (await call(api.GET("/gates/{gateId}/desk", { params: { path: { gateId } } }))).data,
    staleTime: 0,
    refetchInterval: 5_000, // Someone is standing there, and the answer comes from elsewhere.
  });

/** Which gate this is, since when, and whether the device could go on without a connection. */
export function Board({ shift, onEnd }: { shift: Shift; onEnd: () => void }) {
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-x-8 gap-y-4 rounded-xl bg-primary px-6 py-5 text-white">
        <div>
          <h1 className="text-4xl sm:text-4xl">{shift.gate_name}</h1>
          <p className="text-lg">
            {t("You are on shift since {value}.", { value: atTime(shift.started_at) })}
          </p>
        </div>
        <Button className={big} onClick={onEnd}>
          {t("End shift")}
        </Button>
      </div>
      {shift.handover?.note && (
        <Notice tone="warning">
          <p className="text-sm">
            {t("{by} left this note, {value}", {
              by: shift.handover.by,
              value: atTime(shift.handover.at),
            })}
          </p>
          <p className="whitespace-pre-line">{shift.handover.note}</p>
        </Notice>
      )}
      {!shift.building_id && <DeviceState gateId={shift.gate_id} />}
    </div>
  );
}

const refreshEvery = 5 * 60_000;

function DeviceState({ gateId }: { gateId: string }) {
  const client = useQueryClient();
  const [status, setStatus] = useState<DeviceStatus>();
  const [toReview, setToReview] = useState(0);
  const [online, setOnline] = useState(true);
  useEffect(() => {
    let gone = false;
    const refresh = async () => {
      setOnline(navigator.onLine);
      const next = await refreshDevice(gateId).catch((): DeviceStatus => ({ kind: "none" }));
      if (gone) return;
      setStatus(next);
      if (next.kind !== "ready") return;
      setToReview((count) => count + next.toReview);
      void client.invalidateQueries({ queryKey: ["desk", gateId] }); // It may have sent entries.
    };
    void refresh();
    const timer = setInterval(refresh, refreshEvery);
    window.addEventListener("online", refresh);
    window.addEventListener("offline", refresh);
    return () => {
      gone = true;
      clearInterval(timer);
      window.removeEventListener("online", refresh);
      window.removeEventListener("offline", refresh);
    };
  }, [gateId, client]);

  if (!status) return null;
  return (
    <div role="status" className="space-y-3">
      {!online && status.kind === "problem" && (
        <Notice tone="error">
          <p className="font-semibold">{t("There is no connection.")}</p>
          {/* A full load, because the page comes from what this device keeps. */}
          <a href="/gate/offline" className="link">
            {t("Go on without a connection")}
          </a>
        </Notice>
      )}
      {toReview > 0 && (
        <Notice tone="warning">
          {t("{value} The supervisor has been told.", {
            value:
              toReview === 1
                ? t("1 entry that was recorded without a connection broke a rule.")
                : t("{toReview} entries that were recorded without a connection broke a rule.", {
                    toReview,
                  }),
          })}
        </Notice>
      )}
      <p className="text-sm text-muted-foreground">
        {status.kind === "none" &&
          t("This device needs a connection. A supervisor can prepare it to work without one.")}
        {status.kind === "ready" &&
          t("Everything is sent. Without a connection this device can go on until {value}.", {
            value: atTime(status.until),
          })}
        {status.kind === "elsewhere" &&
          t("This device belongs to {gateName}, so here it needs a connection.", {
            gateName: status.gateName,
          })}
        {status.kind === "withdrawn" &&
          t("A supervisor has withdrawn this device. From now on it needs a connection.")}
        {status.kind === "problem" &&
          online &&
          t("This device is not ready to work without a connection: {message}", {
            message: status.message,
          })}
        {status.kind === "problem" &&
          status.unsent > 0 &&
          " " + t("Entries still to be sent: {unsent}.", { unsent: status.unsent })}
      </p>
    </div>
  );
}

export function Who({ visit }: { visit: DeskVisit }) {
  return (
    <div className="min-w-0">
      <p className="text-lg font-semibold break-words">
        {visit.visitor_name}
        {visit.party_size > 1 &&
          " " + t("and {party_size} more", { party_size: visit.party_size - 1 })}
      </p>
      <p>
        {[visit.units, visit.host_names].filter(Boolean).join(", ") ||
          (visit.kind === "society" ? t("The society") : t("No unit"))}
        <span className="text-muted-foreground">
          {" "}
          ({visitPurposes[visit.purpose].toLowerCase()}
          {visit.registration && `, ${visit.registration}`})
        </span>
      </p>
      {visit.entered_at && (
        <p className="text-sm text-muted-foreground">
          {t("Came in at {value}{entry_gate_name}{parking}", {
            value: atTime(visit.entered_at),
            entry_gate_name: visit.entry_gate_name && `, ${visit.entry_gate_name}`,
            parking: visit.parking && t(", parks at {parking}", { parking: visit.parking }),
          })}
        </p>
      )}
      {visit.kind === "scan" && !visit.entered_at && (
        <p className="text-sm text-muted-foreground">
          {t("Asked by scanning the code. Nobody has looked at them yet.")}
        </p>
      )}
      {visit.too_long && <Badge attention>{t("Inside for a long time")}</Badge>}
    </div>
  );
}

const shiftEnd = z.object({ handover_note: optionalText(1000) });

export function EndShift({
  onClose,
  onDone,
}: {
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={t("End your shift?")}
      schema={shiftEnd}
      defaults={{ handover_note: "" }}
      save={t("End shift")}
      onClose={onClose}
      onSave={async (body) => {
        await clearDevice();
        await call(api.POST("/me/shift/end", { body }));
        await onDone("");
      }}
    >
      {(form) => (
        <>
          <p>
            {tx(
              "Visitors who are inside stay on the list for the next guard. <1>Incidents</1> go to the supervisor.",
              {},
              {
                1: (inner) => (
                  <Link href="/incidents" className="link">
                    {inner}
                  </Link>
                ),
              },
            )}
          </p>
          <TextArea
            form={form}
            name="handover_note"
            label={t("Note for the next guard (optional)")}
            rows={3}
          />
        </>
      )}
    </FormDialog>
  );
}
