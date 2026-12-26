"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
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
} from "@/lib/api/client";
import { chosen, headcount, optionalText, text } from "@/lib/forms";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { big, Board, EndShift, useDesk, Who, type Shift } from "./board";
import { CodeField, type Code } from "./code-field";
import { ParcelDialog, ParcelsHere, type ParcelOpen } from "./desk-parcels";
import { MoreDialogs, ThingsHere, type MoreOpen } from "./more";
import { clearDevice } from "./offline/sync";
import { ReportIncident } from "./report-incident";
import { TowerDesk } from "./tower";
import { UnitField } from "./unit-field";
import { atTime, people, purposes, visitPurposes } from "./words";

export function useMyShift() {
  const { me } = useCurrent();
  return useQuery({
    queryKey: ["my-shift", me.context.society_id],
    queryFn: async () => (await call(api.GET("/me/shift"))).data,
  });
}

/** The workplace of a guard: large, few words to type, and always clear about which gate it is. */
export function GateScreen() {
  const { may } = useCurrent();
  const mine = useMyShift();
  if (!may("visitor.entry.record")) {
    return <Notice>Only guards can work at a gate.</Notice>;
  }
  return (
    <Loaded query={mine}>
      {({ shift, gates }) =>
        !shift ? (
          <StartShift gates={gates} />
        ) : shift.building_id ? (
          <TowerDesk key={shift.id} shift={shift} />
        ) : (
          <Desk key={shift.id} shift={shift} />
        )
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
  | { name: "walk-in" | "override" | "incident" | "end" }
  | { name: "decide" | "enter" | "turn-away" | "exit"; visit: DeskVisit }
  | ParcelOpen
  | MoreOpen;

function Desk({ shift }: { shift: Shift }) {
  const gateId = shift.gate_id;
  const at = { params: { path: { gateId } } };
  const { open, done, show, close, finish } = useDialogs<Open>();
  const desk = useDesk(gateId);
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
        <div className="mt-6 grid gap-3 border-t border-border pt-6 sm:grid-cols-2">
          <Button className={big} onClick={() => show({ name: "walk-in" })}>
            Visitor without a code
          </Button>
          <Button className={big} onClick={() => show({ name: "for-society" })}>
            Someone for the society
          </Button>
          <Button className={big} onClick={() => show({ name: "take-in" })}>
            Take in a parcel
          </Button>
          <Button className={big} onClick={() => show({ name: "ask-things" })}>
            Things leave without a pass
          </Button>
          <Button className={big} onClick={() => show({ name: "child" })}>
            A child leaves alone
          </Button>
          <Button className={big} onClick={() => show({ name: "vehicle" })}>
            Whose vehicle is this?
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
                  <ul className="divide-y divide-border">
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
                  <ul className="divide-y divide-border">
                    {inside.map((visit) => (
                      <li
                        key={visit.id}
                        className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3"
                      >
                        <Who visit={visit} />
                        <div className="flex flex-wrap gap-3">
                          <Button variant="quiet" onClick={() => show({ name: "park", visit })}>
                            Parking<span className="sr-only"> for {visit.visitor_name}</span>
                          </Button>
                          <Button onClick={() => show({ name: "exit", visit })}>
                            Record exit<span className="sr-only"> of {visit.visitor_name}</span>
                          </Button>
                        </div>
                      </li>
                    ))}
                  </ul>
                )}
              </Panel>
            </Section>
          </>
        )}
      </Loaded>
      <ThingsHere gateId={gateId} onShow={(name, pass) => show({ name, pass })} />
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

function answerOf(visit: DeskVisit, now: string): string {
  if (visit.status === "approved") return "The household said yes.";
  if (visit.status === "denied") return "The household said no.";
  if (overdue(visit, now)) return "Nobody has answered. You decide.";
  return `Asked at ${atTime(visit.asked_at)}. The household can answer until ${atTime(visit.answer_by!)}.`;
}

const overdue = (visit: DeskVisit, now: string) =>
  visit.status === "waiting" && Date.parse(now) >= Date.parse(visit.answer_by!);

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
      className={`space-y-3 border-l-4 px-4 py-4 ${visit.status === "denied" ? "border-destructive" : visit.status === "approved" ? "border-primary" : "border-warning"}`}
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
        <p className="text-sm text-muted-foreground">
          Nobody there has agreed to be phoned by the gate.
        </p>
      )}
    </li>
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
const override = z.object({
  visitor_name: text(120),
  party_size: headcount,
  registration: optionalText(20),
  reason: text(500),
});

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
      return <EndShift onClose={onClose} onDone={onDone} />;
    case "take-in":
    case "hand-over":
    case "return":
      return <ParcelDialog gateId={gateId} open={open} onClose={onClose} onDone={onDone} />;
    default:
      return <MoreDialogs gateId={gateId} open={open} onClose={onClose} onDone={onDone} />;
  }
}
