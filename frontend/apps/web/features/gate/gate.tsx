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
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { big, Board, EndShift, useDesk, Who, type Shift } from "./board";
import { CodeField, type Code } from "./code-field";
import { ParcelDialog, ParcelsHere, type ParcelOpen } from "./desk-parcels";
import { GroupDialog, GroupExit, WorksHere } from "./group";
import { MoreDialogs, ThingsHere, type MoreOpen } from "./more";
import { clearDevice } from "./offline/sync";
import { PlacesToday } from "./places-today";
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
    return <Notice>{t("Only guards can work at a gate.")}</Notice>;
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
        title={t("Start your shift")}
        intro={t("Everything you record from now on carries your name and this gate.")}
      />
      <div className="space-y-4">
        <FormError message={start.error ? errorMessage(start.error) : undefined} />
        {gates.length === 0 && <Notice>{t("There is no open gate at which you can work.")}</Notice>}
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
  | { name: "checked"; code: Code | { pass_id: string }; found: CheckedCode }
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
    mutationFn: async (code: Code | { pass_id: string }) => ({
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
          <p>
            {t("The list below is not up to date: {value}", { value: errorMessage(desk.error) })}
          </p>
        </Notice>
      )}
      <Done message={done} />
      <Panel className="p-4 sm:p-6">
        <CodeField
          label={t("Code of the visitor")}
          hint={t("Six digits, or the QR code. It works for coming in and for leaving.")}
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
            {t("Visitor without a code")}
          </Button>
          <Button className={big} onClick={() => show({ name: "for-society" })}>
            {t("Someone for the society")}
          </Button>
          <Button className={big} onClick={() => show({ name: "take-in" })}>
            {t("Take in a parcel")}
          </Button>
          <Button className={big} onClick={() => show({ name: "ask-things" })}>
            {t("Things leave without a pass")}
          </Button>
          <Button className={big} onClick={() => show({ name: "child" })}>
            {t("A child leaves alone")}
          </Button>
          <Button className={big} onClick={() => show({ name: "vehicle" })}>
            {t("Whose vehicle is this?")}
          </Button>
          <Button className={big} onClick={() => show({ name: "incident" })}>
            {t("Report an incident")}
          </Button>
          <Button variant="danger" className={big} onClick={() => show({ name: "override" })}>
            {t("Emergency: let in now")}
          </Button>
        </div>
      </Panel>

      <GateDevices gateId={gateId} />

      <Loaded query={desk}>
        {() => (
          <>
            <Section title={t("Waiting at the gate")}>
              <p role="status" className="sr-only">
                {here.map((v) => `${v.visitor_name}: ${answerOf(v, now)}`).join(". ")}
              </p>
              <FormError message={phone.error ? errorMessage(phone.error) : undefined} />
              <Panel>
                {here.length === 0 ? (
                  <Empty>{t("Nobody is waiting.")}</Empty>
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
            <Section title={t("Inside now")}>
              <Panel>
                {inside.length === 0 ? (
                  <Empty>{t("No visitors are inside.")}</Empty>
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
                            {t("Parking")}
                            <span className="sr-only">
                              {" "}
                              {t("for {visitor_name}", { visitor_name: visit.visitor_name })}
                            </span>
                          </Button>
                          <Button onClick={() => show({ name: "exit", visit })}>
                            {t("Record exit")}
                            <span className="sr-only">
                              {" "}
                              {t("of {visitor_name}", { visitor_name: visit.visitor_name })}
                            </span>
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
      <WorksHere
        gateId={gateId}
        busy={check.isPending}
        onPick={(work) => check.mutate({ pass_id: work.pass_id })}
      />
      <PlacesToday gateId={gateId} />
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
  if (visit.status === "approved") return t("The household said yes.");
  if (visit.status === "denied") return t("The household said no.");
  if (overdue(visit, now) && visit.kind === "scan")
    return t("Nobody has answered. Call them, or enter the visitor yourself.");
  if (overdue(visit, now)) return t("Nobody has answered. You decide.");
  return t("Asked at {value}. The household can answer until {value2}.", {
    value: atTime(visit.asked_at),
    value2: atTime(visit.answer_by!),
  });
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
            {t("Let in")}
            {name}
          </Button>
        )}
        {visit.status === "waiting" && visit.can_call && (
          <Button className={big} busy={calling} onClick={onCall}>
            {t("Phone the household")}
            <span className="sr-only">
              {" "}
              {t("about {visitor_name}", { visitor_name: visit.visitor_name })}
            </span>
          </Button>
        )}
        {/* Nobody but the visitor has said who this is, so the guard enters them anew. */}
        {late && visit.kind !== "scan" && (
          <Button className={big} onClick={() => onShow("decide")}>
            {t("Let in with a reason")}
            {name}
          </Button>
        )}
        <Button className={big} onClick={() => onShow("turn-away")}>
          {t("Did not come in")}
          {name}
        </Button>
      </div>
      {visit.status === "waiting" && !visit.can_call && (
        <p className="text-sm text-muted-foreground">
          {t("Nobody there has agreed to be phoned by the gate.")}
        </p>
      )}
    </li>
  );
}

const arrival = z.object({ party_size: headcount, registration: optionalText(20) });
const walkIn = z.object({
  unit_id: chosen(say("Choose a unit.")),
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
      if (found.people) {
        return (
          <GroupDialog
            gateId={gateId}
            shown={code}
            found={found}
            onClose={onClose}
            onDone={onDone}
          />
        );
      }
      if (found.inside_visit_id) {
        return (
          <ActionDialog
            title={t("{name} is inside", { name: found.name })}
            confirm={t("Record exit")}
            tone="primary"
            onClose={onClose}
            onSave={async () => {
              await call(api.POST("/gates/{gateId}/exits", { params: { path }, body: code }));
              await onDone(t("{name} left.", { name: found.name }));
            }}
          >
            <p className="text-lg">
              {t("Came in at {value}, {units}.", {
                value: atTime(found.inside_since!),
                units: found.units,
              })}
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
          save={t("Let in")}
          onClose={onClose}
          onSave={async (values, key) => {
            await call(
              api.POST("/gates/{gateId}/entries", {
                params: once(key),
                body: { ...code, ...values },
              }),
            );
            await onDone(t("{name} came in.", { name: found.name }));
          }}
        >
          {(form) => (
            <>
              <p className="text-xl">
                <span className="font-semibold">{found.units}</span>, {found.host_names}
              </p>
              <p>{t("{purpose}. The code is valid.", { purpose: visitPurposes[found.purpose] })}</p>
              {found.kind === "pass" && (
                <Input
                  form={form}
                  name="party_size"
                  type="number"
                  min={1}
                  max={found.party_size}
                  label={t("How many people")}
                  hint={t("Invited: {value}.", { value: people(found.party_size) })}
                />
              )}
              <Input
                form={form}
                name="registration"
                autoCapitalize="characters"
                label={t("Vehicle (optional)")}
              />
            </>
          )}
        </FormDialog>
      );
    }
    case "walk-in":
      return (
        <FormDialog
          title={t("Visitor without a code")}
          schema={walkIn}
          defaults={{
            unit_id: "",
            visitor_name: "",
            purpose: "delivery",
            party_size: "1",
            phone: "",
            registration: "",
          }}
          save={t("Ask the household")}
          onClose={onClose}
          onSave={async (body, key) => {
            await call(api.POST("/gates/{gateId}/walk-ins", { params: once(key), body }));
            await onDone(
              t("The household of {code} was asked. They have five minutes.", { code: unit!.code }),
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
              <Input form={form} name="visitor_name" label={t("Name or company")} />
              <Select
                form={form}
                name="purpose"
                label={t("Comes for")}
                options={choices(purposes)}
              />
              <Input
                form={form}
                name="party_size"
                type="number"
                min={1}
                max={50}
                label={t("How many people")}
              />
              <Input
                form={form}
                name="registration"
                autoCapitalize="characters"
                label={t("Vehicle (optional)")}
              />
              <Input
                form={form}
                name="phone"
                type="tel"
                label={t("Phone of the visitor (optional)")}
              />
            </>
          )}
        </FormDialog>
      );
    case "enter": {
      const { visit } = open;
      return (
        <FormDialog
          title={t("Let in {visitor_name}", { visitor_name: visit.visitor_name })}
          schema={arrival}
          defaults={{
            party_size: String(visit.party_size),
            registration: visit.registration ?? "",
          }}
          save={t("Let in")}
          onClose={onClose}
          onSave={async (values, key) => {
            await call(
              api.POST("/gates/{gateId}/entries", {
                params: once(key),
                body: { visit_id: visit.id, ...values },
              }),
            );
            await onDone(t("{visitor_name} came in.", { visitor_name: visit.visitor_name }));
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
                label={t("How many people")}
              />
              <Input
                form={form}
                name="registration"
                autoCapitalize="characters"
                label={t("Vehicle (optional)")}
              />
            </>
          )}
        </FormDialog>
      );
    }
    case "decide":
      return (
        <ReasonDialog
          title={t("Let in {visitor_name} without an answer?", {
            visitor_name: open.visit.visitor_name,
          })}
          confirm={t("Let in")}
          onClose={onClose}
          onSave={async (reason) => {
            await call(
              api.POST("/gates/{gateId}/entries", {
                params: { path },
                body: { visit_id: open.visit.id, reason },
              }),
            );
            await onDone(
              t("{visitor_name} came in. The supervisor will see your reason.", {
                visitor_name: open.visit.visitor_name,
              }),
            );
          }}
        >
          <p>
            {t(
              "The household and the supervisor are told. Your name and your reason stay on record.",
            )}
          </p>
        </ReasonDialog>
      );
    case "turn-away":
      return (
        <ActionDialog
          title={t("{visitor_name} did not come in?", { visitor_name: open.visit.visitor_name })}
          confirm={t("Take off the list")}
          tone="primary"
          onClose={onClose}
          onSave={async () => {
            await call(
              api.POST("/gates/{gateId}/refusals", {
                params: { path },
                body: { visit_id: open.visit.id },
              }),
            );
            await onDone(
              t("{visitor_name} did not come in.", { visitor_name: open.visit.visitor_name }),
            );
          }}
        >
          <p>{t("To come in later, they have to be registered again.")}</p>
        </ActionDialog>
      );
    case "exit":
      if (open.visit.people) {
        return <GroupExit gateId={gateId} visit={open.visit} onClose={onClose} onDone={onDone} />;
      }
      return (
        <ActionDialog
          title={t("{visitor_name} leaves?", { visitor_name: open.visit.visitor_name })}
          confirm={t("Record exit")}
          tone="primary"
          onClose={onClose}
          onSave={async () => {
            await call(
              api.POST("/gates/{gateId}/exits", {
                params: { path },
                body: { visit_id: open.visit.id },
              }),
            );
            await onDone(t("{visitor_name} left.", { visitor_name: open.visit.visitor_name }));
          }}
        >
          <Who visit={open.visit} />
        </ActionDialog>
      );
    case "override":
      return (
        <FormDialog
          title={t("Emergency: let in now")}
          schema={override}
          defaults={{ visitor_name: "", party_size: "1", registration: "", reason: "" }}
          save={t("Let in now")}
          tone="danger"
          onClose={onClose}
          onSave={async (body, key) => {
            await call(api.POST("/gates/{gateId}/overrides", { params: once(key), body }));
            await onDone(
              t("{visitor_name} came in. The supervisor has been told.", {
                visitor_name: body.visitor_name,
              }),
            );
          }}
        >
          {(form) => (
            <>
              <p>
                {t(
                  "Nobody is asked and nothing is checked. The supervisor is told at once and reviews it.",
                )}
              </p>
              <Input
                form={form}
                name="visitor_name"
                label={t("Who")}
                hint={t("Such as Ambulance.")}
              />
              <TextArea form={form} name="reason" label={t("Reason")} rows={2} />
              <Input
                form={form}
                name="party_size"
                type="number"
                min={1}
                max={50}
                label={t("How many people")}
              />
              <Input
                form={form}
                name="registration"
                autoCapitalize="characters"
                label={t("Vehicle (optional)")}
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
            onDone(
              t("The incident was reported. You find it under “Incidents”, with what follows."),
            )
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
