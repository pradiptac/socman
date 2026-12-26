"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useEffect, useState } from "react";
import { z } from "zod";

import {
  ActionDialog,
  Done,
  FormDialog,
  Input,
  ReasonDialog,
  Select,
  TextArea,
} from "@/components/forms";
import {
  Button,
  Empty,
  FormError,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { GateDevices } from "@/features/devices/at-gate";
import { choices, codesOf } from "@/features/property/words";
import {
  api,
  call,
  errorMessage,
  type CheckedCode,
  type DeskVisit,
  type GateUnit,
  type MyShift,
  type Parcel,
} from "@/lib/api/client";
import { chosen, headcount, optionalText, text } from "@/lib/forms";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { CodeField, type Code } from "./code-field";
import { clearDevice, refreshDevice, type DeviceStatus } from "./offline/sync";
import { ReportIncident } from "./report-incident";
import { UnitField } from "./unit-field";
import { atTime, people, purposes, visitPurposes } from "./words";

type Shift = NonNullable<MyShift["shift"]>;

const big = "min-h-14 text-lg";

/** The workplace of a guard: large, few words to type, and always clear about which gate it is. */
export function GateScreen() {
  const { me, may } = useCurrent();
  const mine = useQuery({
    queryKey: ["my-shift", me.context.society_id],
    queryFn: async () => (await call(api.GET("/me/shift"))).data,
  });
  if (!may("visitor.entry.record")) {
    return <Notice>Only guards can work at a gate.</Notice>;
  }
  return (
    <Loaded query={mine}>
      {({ shift, gates }) =>
        shift ? <Desk key={shift.id} shift={shift} /> : <StartShift gates={gates} />
      }
    </Loaded>
  );
}

function StartShift({ gates }: Pick<MyShift, "gates">) {
  const client = useQueryClient();
  const start = useMutation({
    mutationFn: (gateId: string) =>
      call(api.POST("/gates/{gateId}/shifts", { params: { path: { gateId } } })),
    onSuccess: () => client.invalidateQueries({ queryKey: ["my-shift"] }),
  });
  // A supervisor may have ended the shift for which this device still keeps something.
  useEffect(() => void clearDevice().catch(() => {}), []);
  return (
    <>
      <PageHeader
        title="Start your shift"
        intro="Everything you record from now on carries your name and this gate."
      />
      <div className="space-y-4">
        <FormError message={start.error ? errorMessage(start.error) : undefined} />
        {gates.length === 0 && <Notice>There is no open gate at which you can work.</Notice>}
        <ul className="grid gap-4 sm:grid-cols-2">
          {gates.map((gate) => (
            <li key={gate.id}>
              <Button
                variant="primary"
                busy={start.isPending}
                className="min-h-24 w-full text-2xl"
                onClick={() => start.mutate(gate.id)}
              >
                {gate.name}
              </Button>
            </li>
          ))}
        </ul>
      </div>
    </>
  );
}

type Open =
  | { name: "checked"; code: Code; found: CheckedCode }
  | { name: "walk-in" | "parcel" | "override" | "incident" | "end" }
  | { name: "decide" | "enter" | "turn-away" | "exit"; visit: DeskVisit }
  | { name: "hand-over" | "return"; parcel: Parcel };

function Desk({ shift }: { shift: Shift }) {
  const gateId = shift.gate_id;
  const at = { params: { path: { gateId } } };
  const { open, done, show, close, finish } = useDialogs<Open>();
  const desk = useQuery({
    queryKey: ["desk", gateId],
    queryFn: async () => (await call(api.GET("/gates/{gateId}/desk", at))).data,
    staleTime: 0,
    refetchInterval: 5_000, // Someone is standing there, and the answer comes from elsewhere.
  });
  const check = useMutation({
    mutationFn: async (code: Code) => ({
      code,
      found: (await call(api.POST("/gates/{gateId}/checks", { ...at, body: code }))).data,
    }),
    onSuccess: (result) => show({ name: "checked", ...result }),
  });
  const phone = useMutation({
    mutationFn: async (visit: DeskVisit) =>
      (await call(api.POST("/gates/{gateId}/calls", { ...at, body: { visit_id: visit.id } }))).data,
    onSuccess: (host) => {
      const link = document.createElement("a");
      link.href = `tel:${host.phone.replace(/[^\d+]/g, "")}`;
      link.click();
    },
  });
  const visits = desk.data?.visits ?? [];
  const here = visits.filter((visit) => visit.status !== "inside");
  const inside = visits.filter((visit) => visit.status === "inside");
  const now = desk.data?.now ?? "";

  return (
    <div className="space-y-8">
      <Board shift={shift} onEnd={() => show({ name: "end" })} />
      {desk.error && desk.data && (
        <Notice tone="error">
          <p>The list below is not up to date: {errorMessage(desk.error)}</p>
        </Notice>
      )}
      <Done message={done} />
      <Panel className="p-4 sm:p-6">
        <CodeField
          label="Code of the visitor"
          hint="Six digits, or the QR code. It works for coming in and for leaving."
          busy={check.isPending}
          onCode={check.mutate}
        >
          {check.error && !check.isPending && (
            <Notice tone="error">
              <span className="text-lg font-semibold">{errorMessage(check.error)}</span>
            </Notice>
          )}
        </CodeField>
        <div className="mt-6 grid gap-3 border-t border-line pt-6 sm:grid-cols-2">
          <Button className={big} onClick={() => show({ name: "walk-in" })}>
            Visitor without a code
          </Button>
          <Button className={big} onClick={() => show({ name: "parcel" })}>
            Take in a parcel
          </Button>
          <Button className={big} onClick={() => show({ name: "incident" })}>
            Report an incident
          </Button>
          <Button variant="danger" className={big} onClick={() => show({ name: "override" })}>
            Emergency: let in now
          </Button>
        </div>
      </Panel>

      <GateDevices gateId={gateId} />

      <Loaded query={desk}>
        {() => (
          <>
            <Section title="Waiting at the gate">
              <p role="status" className="sr-only">
                {here.map((v) => `${v.visitor_name}: ${answerOf(v, now)}`).join(". ")}
              </p>
              <FormError message={phone.error ? errorMessage(phone.error) : undefined} />
              <Panel>
                {here.length === 0 ? (
                  <Empty>Nobody is waiting.</Empty>
                ) : (
                  <ul className="divide-y divide-line">
                    {here.map((visit) => (
                      <Waiting
                        key={visit.id}
                        visit={visit}
                        now={now}
                        calling={phone.isPending}
                        onCall={() => phone.mutate(visit)}
                        onShow={(name) => show({ name, visit })}
                      />
                    ))}
                  </ul>
                )}
              </Panel>
            </Section>
            <Section title="Inside now">
              <Panel>
                {inside.length === 0 ? (
                  <Empty>No visitors are inside.</Empty>
                ) : (
                  <ul className="divide-y divide-line">
                    {inside.map((visit) => (
                      <li
                        key={visit.id}
                        className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3"
                      >
                        <Who visit={visit} />
                        <Button onClick={() => show({ name: "exit", visit })}>
                          Record exit<span className="sr-only"> of {visit.visitor_name}</span>
                        </Button>
                      </li>
                    ))}
                  </ul>
                )}
              </Panel>
            </Section>
          </>
        )}
      </Loaded>
      <ParcelsHere gateId={gateId} onShow={(name, parcel) => show({ name, parcel })} />

      {open && (
        <DeskDialogs
          gateId={gateId}
          open={open}
          onClose={close}
          onDone={(message) => {
            check.reset(); // What it says is about an earlier visitor.
            return finish(message);
          }}
        />
      )}
    </div>
  );
}

/** Which gate this is, since when, and whether the device could go on without a connection. */
function Board({ shift, onEnd }: { shift: Shift; onEnd: () => void }) {
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-x-8 gap-y-4 rounded-lg bg-accent px-6 py-5 text-white">
        <div>
          <h1 className="text-4xl">{shift.gate_name}</h1>
          <p className="text-lg">You are on shift since {atTime(shift.started_at)}.</p>
        </div>
        <Button className={big} onClick={onEnd}>
          End shift
        </Button>
      </div>
      {shift.handover?.note && (
        <Notice tone="warning">
          <p className="text-sm">
            {shift.handover.by} left this note, {atTime(shift.handover.at)}
          </p>
          <p className="whitespace-pre-line">{shift.handover.note}</p>
        </Notice>
      )}
      <DeviceState gateId={shift.gate_id} />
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
          <p className="font-semibold">There is no connection.</p>
          {/* A full load, because the page comes from what this device keeps. */}
          <a href="/gate/offline" className="link">
            Go on without a connection
          </a>
        </Notice>
      )}
      {toReview > 0 && (
        <Notice tone="warning">
          {toReview === 1
            ? "1 entry that was recorded without a connection broke a rule."
            : `${toReview} entries that were recorded without a connection broke a rule.`}{" "}
          The supervisor has been told.
        </Notice>
      )}
      <p className="text-sm text-muted">
        {status.kind === "none" &&
          "This device needs a connection. A supervisor can prepare it to work without one."}
        {status.kind === "ready" &&
          `Everything is sent. Without a connection this device can go on until ${atTime(status.until)}.`}
        {status.kind === "elsewhere" &&
          `This device belongs to ${status.gateName}, so here it needs a connection.`}
        {status.kind === "withdrawn" &&
          "A supervisor has withdrawn this device. From now on it needs a connection."}
        {status.kind === "problem" &&
          online &&
          `This device is not ready to work without a connection: ${status.message}`}
        {status.kind === "problem" &&
          status.unsent > 0 &&
          ` Entries still to be sent: ${status.unsent}.`}
      </p>
    </div>
  );
}

function answerOf(visit: DeskVisit, now: string): string {
  if (visit.status === "approved") return "The household said yes.";
  if (visit.status === "denied") return "The household said no.";
  if (overdue(visit, now)) return "Nobody has answered. You decide.";
  return `Asked at ${atTime(visit.asked_at)}. The household can answer until ${atTime(visit.answer_by!)}.`;
}

const overdue = (visit: DeskVisit, now: string) =>
  visit.status === "waiting" && Date.parse(now) >= Date.parse(visit.answer_by!);

function Who({ visit }: { visit: DeskVisit }) {
  return (
    <div className="min-w-0">
      <p className="text-lg font-semibold break-words">
        {visit.visitor_name}
        {visit.party_size > 1 && ` and ${visit.party_size - 1} more`}
      </p>
      <p>
        {[visit.units, visit.host_names].filter(Boolean).join(", ") || "No unit"}
        <span className="text-muted">
          {" "}
          ({visitPurposes[visit.purpose].toLowerCase()}
          {visit.registration && `, ${visit.registration}`})
        </span>
      </p>
      {visit.entered_at && (
        <p className="text-sm text-muted">
          Came in at {atTime(visit.entered_at)}
          {visit.entry_gate_name && `, ${visit.entry_gate_name}`}
        </p>
      )}
    </div>
  );
}

function Waiting({
  visit,
  now,
  calling,
  onCall,
  onShow,
}: {
  visit: DeskVisit;
  now: string;
  calling: boolean;
  onCall: () => void;
  onShow: (name: "decide" | "enter" | "turn-away") => void;
}) {
  const name = <span className="sr-only"> {visit.visitor_name}</span>;
  const late = overdue(visit, now);
  return (
    <li
      className={`space-y-3 border-l-4 px-4 py-4 ${visit.status === "denied" ? "border-danger" : visit.status === "approved" ? "border-accent" : "border-marigold"}`}
    >
      <Who visit={visit} />
      <p className="text-lg font-medium">{answerOf(visit, now)}</p>
      <div className="flex flex-wrap gap-3">
        {visit.status === "approved" && (
          <Button variant="primary" className={big} onClick={() => onShow("enter")}>
            Let in{name}
          </Button>
        )}
        {visit.status === "waiting" && visit.can_call && (
          <Button className={big} busy={calling} onClick={onCall}>
            Phone the household<span className="sr-only"> about {visit.visitor_name}</span>
          </Button>
        )}
        {late && (
          <Button className={big} onClick={() => onShow("decide")}>
            Let in with a reason{name}
          </Button>
        )}
        <Button className={big} onClick={() => onShow("turn-away")}>
          Did not come in{name}
        </Button>
      </div>
      {visit.status === "waiting" && !visit.can_call && (
        <p className="text-sm text-muted">Nobody there has agreed to be phoned by the gate.</p>
      )}
    </li>
  );
}

function ParcelsHere({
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
    <Section title="Parcels at this gate">
      <Loaded query={parcels}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>No parcels are waiting.</Empty>
            ) : (
              <ul className="divide-y divide-line">
                {rows.map((parcel) => (
                  <li
                    key={parcel.id}
                    className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3"
                  >
                    <div>
                      <p className="text-lg font-semibold">{parcel.unit_code}</p>
                      <p>{[parcel.carrier, parcel.description].filter(Boolean).join(", ")}</p>
                      <p className="text-sm text-muted">Arrived {atTime(parcel.received_at)}</p>
                    </div>
                    <div className="flex flex-wrap gap-3">
                      <Button onClick={() => onShow("hand-over", parcel)}>
                        Hand over<span className="sr-only"> the parcel for {parcel.unit_code}</span>
                      </Button>
                      <Button variant="quiet" onClick={() => onShow("return", parcel)}>
                        Give back<span className="sr-only"> the parcel for {parcel.unit_code}</span>
                      </Button>
                    </div>
                  </li>
                ))}
              </ul>
            )}
            <LoadMore query={parcels} words="Show more parcels" />
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

const arrival = z.object({ party_size: headcount, registration: optionalText(20) });
const walkIn = z.object({
  unit_id: chosen("Choose a unit."),
  visitor_name: text(120),
  purpose: z.enum(codesOf(purposes)),
  party_size: headcount,
  phone: optionalText(30),
  registration: optionalText(20),
});
const newParcel = z.object({
  unit_id: chosen("Choose a unit."),
  carrier: text(80),
  description: optionalText(200),
});
const override = z.object({
  visitor_name: text(120),
  party_size: headcount,
  registration: optionalText(20),
  reason: text(500),
});
const handover = z.object({ to: text(200) });
const shiftEnd = z.object({ handover_note: optionalText(1000) });

function DeskDialogs({
  gateId,
  open,
  onClose,
  onDone,
}: {
  gateId: string;
  open: Open;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const path = { gateId };
  const once = (key: string) => ({ path, header: { "Idempotency-Key": key } });
  const [unit, setUnit] = useState<GateUnit | null>(null);

  switch (open.name) {
    case "checked": {
      const { code, found } = open;
      if (found.inside_visit_id) {
        return (
          <ActionDialog
            title={`${found.name} is inside`}
            confirm="Record exit"
            tone="primary"
            onClose={onClose}
            onSave={async () => {
              await call(api.POST("/gates/{gateId}/exits", { params: { path }, body: code }));
              await onDone(`${found.name} left.`);
            }}
          >
            <p className="text-lg">
              Came in at {atTime(found.inside_since!)}, {found.units}.
            </p>
          </ActionDialog>
        );
      }
      return (
        <FormDialog
          title={found.name}
          schema={arrival}
          defaults={{
            party_size: String(found.party_size),
            registration: found.registration ?? "",
          }}
          save="Let in"
          onClose={onClose}
          onSave={async (values, key) => {
            await call(
              api.POST("/gates/{gateId}/entries", {
                params: once(key),
                body: { ...code, ...values },
              }),
            );
            await onDone(`${found.name} came in.`);
          }}
        >
          {(form) => (
            <>
              <p className="text-xl">
                <span className="font-semibold">{found.units}</span>, {found.host_names}
              </p>
              <p>{visitPurposes[found.purpose]}. The code is valid.</p>
              {found.kind === "pass" && (
                <Input
                  form={form}
                  name="party_size"
                  type="number"
                  min={1}
                  max={found.party_size}
                  label="How many people"
                  hint={`Invited: ${people(found.party_size)}.`}
                />
              )}
              <Input
                form={form}
                name="registration"
                autoCapitalize="characters"
                label="Vehicle (optional)"
              />
            </>
          )}
        </FormDialog>
      );
    }
    case "walk-in":
      return (
        <FormDialog
          title="Visitor without a code"
          schema={walkIn}
          defaults={{
            unit_id: "",
            visitor_name: "",
            purpose: "delivery",
            party_size: "1",
            phone: "",
            registration: "",
          }}
          save="Ask the household"
          onClose={onClose}
          onSave={async (body, key) => {
            await call(api.POST("/gates/{gateId}/walk-ins", { params: once(key), body }));
            await onDone(`The household of ${unit!.code} was asked. They have five minutes.`);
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
              <Input form={form} name="visitor_name" label="Name or company" />
              <Select form={form} name="purpose" label="Comes for" options={choices(purposes)} />
              <Input
                form={form}
                name="party_size"
                type="number"
                min={1}
                max={50}
                label="How many people"
              />
              <Input
                form={form}
                name="registration"
                autoCapitalize="characters"
                label="Vehicle (optional)"
              />
              <Input form={form} name="phone" type="tel" label="Phone of the visitor (optional)" />
            </>
          )}
        </FormDialog>
      );
    case "enter": {
      const { visit } = open;
      return (
        <FormDialog
          title={`Let in ${visit.visitor_name}`}
          schema={arrival}
          defaults={{
            party_size: String(visit.party_size),
            registration: visit.registration ?? "",
          }}
          save="Let in"
          onClose={onClose}
          onSave={async (values, key) => {
            await call(
              api.POST("/gates/{gateId}/entries", {
                params: once(key),
                body: { visit_id: visit.id, ...values },
              }),
            );
            await onDone(`${visit.visitor_name} came in.`);
          }}
        >
          {(form) => (
            <>
              <p className="text-xl">
                <span className="font-semibold">{visit.units}</span>, {visit.host_names}
              </p>
              <Input
                form={form}
                name="party_size"
                type="number"
                min={1}
                max={visit.party_size}
                label="How many people"
              />
              <Input
                form={form}
                name="registration"
                autoCapitalize="characters"
                label="Vehicle (optional)"
              />
            </>
          )}
        </FormDialog>
      );
    }
    case "decide":
      return (
        <ReasonDialog
          title={`Let in ${open.visit.visitor_name} without an answer?`}
          confirm="Let in"
          onClose={onClose}
          onSave={async (reason) => {
            await call(
              api.POST("/gates/{gateId}/entries", {
                params: { path },
                body: { visit_id: open.visit.id, reason },
              }),
            );
            await onDone(
              `${open.visit.visitor_name} came in. The supervisor will see your reason.`,
            );
          }}
        >
          <p>
            The household and the supervisor are told. Your name and your reason stay on record.
          </p>
        </ReasonDialog>
      );
    case "turn-away":
      return (
        <ActionDialog
          title={`${open.visit.visitor_name} did not come in?`}
          confirm="Take off the list"
          tone="primary"
          onClose={onClose}
          onSave={async () => {
            await call(
              api.POST("/gates/{gateId}/refusals", {
                params: { path },
                body: { visit_id: open.visit.id },
              }),
            );
            await onDone(`${open.visit.visitor_name} did not come in.`);
          }}
        >
          <p>To come in later, they have to be registered again.</p>
        </ActionDialog>
      );
    case "exit":
      return (
        <ActionDialog
          title={`${open.visit.visitor_name} leaves?`}
          confirm="Record exit"
          tone="primary"
          onClose={onClose}
          onSave={async () => {
            await call(
              api.POST("/gates/{gateId}/exits", {
                params: { path },
                body: { visit_id: open.visit.id },
              }),
            );
            await onDone(`${open.visit.visitor_name} left.`);
          }}
        >
          <Who visit={open.visit} />
        </ActionDialog>
      );
    case "override":
      return (
        <FormDialog
          title="Emergency: let in now"
          schema={override}
          defaults={{ visitor_name: "", party_size: "1", registration: "", reason: "" }}
          save="Let in now"
          tone="danger"
          onClose={onClose}
          onSave={async (body, key) => {
            await call(api.POST("/gates/{gateId}/overrides", { params: once(key), body }));
            await onDone(`${body.visitor_name} came in. The supervisor has been told.`);
          }}
        >
          {(form) => (
            <>
              <p>
                Nobody is asked and nothing is checked. The supervisor is told at once and reviews
                it.
              </p>
              <Input form={form} name="visitor_name" label="Who" hint="Such as Ambulance." />
              <TextArea form={form} name="reason" label="Reason" rows={2} />
              <Input
                form={form}
                name="party_size"
                type="number"
                min={1}
                max={50}
                label="How many people"
              />
              <Input
                form={form}
                name="registration"
                autoCapitalize="characters"
                label="Vehicle (optional)"
              />
            </>
          )}
        </FormDialog>
      );
    case "parcel":
      return (
        <FormDialog
          title="Take in a parcel"
          schema={newParcel}
          defaults={{ unit_id: "", carrier: "", description: "" }}
          save="Take in parcel"
          onClose={onClose}
          onSave={async (body, key) => {
            await call(api.POST("/gates/{gateId}/parcels", { params: once(key), body }));
            await onDone(`The parcel for ${unit!.code} is here. The household has been told.`);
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
              <Input form={form} name="carrier" label="Delivered by" />
              <Input form={form} name="description" label="What it looks like (optional)" />
            </>
          )}
        </FormDialog>
      );
    case "hand-over":
      return (
        <FormDialog
          title={`Parcel for ${open.parcel.unit_code}`}
          schema={handover}
          defaults={{ to: "" }}
          save="Hand over"
          onClose={onClose}
          onSave={async (body) => {
            await call(
              api.POST("/parcels/{parcelId}/hand-over", {
                params: { path: { parcelId: open.parcel.id } },
                body,
              }),
            );
            await onDone(`The parcel for ${open.parcel.unit_code} was handed over.`);
          }}
        >
          {(form) => <Input form={form} name="to" label="Who takes it" />}
        </FormDialog>
      );
    case "return":
      return (
        <ReasonDialog
          title={`Give back the parcel for ${open.parcel.unit_code}?`}
          confirm="Give back"
          onClose={onClose}
          onSave={async (reason) => {
            await call(
              api.POST("/parcels/{parcelId}/return", {
                params: { path: { parcelId: open.parcel.id } },
                body: { reason },
              }),
            );
            await onDone(`The parcel for ${open.parcel.unit_code} went back.`);
          }}
        />
      );
    case "incident":
      return (
        <ReportIncident
          gateId={gateId}
          onClose={onClose}
          onDone={() =>
            onDone("The incident was reported. You find it under “Incidents”, with what follows.")
          }
        />
      );
    case "end":
      return (
        <FormDialog
          title="End your shift?"
          schema={shiftEnd}
          defaults={{ handover_note: "" }}
          save="End shift"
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
                Visitors who are inside stay on the list for the next guard.{" "}
                <Link href="/incidents" className="link">
                  Incidents
                </Link>{" "}
                go to the supervisor.
              </p>
              <TextArea
                form={form}
                name="handover_note"
                label="Note for the next guard (optional)"
                rows={3}
              />
            </>
          )}
        </FormDialog>
      );
  }
}
