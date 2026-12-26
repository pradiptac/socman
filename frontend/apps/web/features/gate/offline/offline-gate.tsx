"use client";

import { useCallback, useEffect, useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, TextArea } from "@/components/forms";
import { Button, Dialog, Empty, Notice, Panel, Section } from "@/components/ui";
import type { OfflineEvent } from "@/lib/api/client";
import { headcount, optionalText, text } from "@/lib/forms";

import { CodeField, type Code } from "../code-field";
import { atTime, people, visitPurposes } from "../words";
import { bundleState, insideNow, judge, type Inside, type Verdict } from "./rules";
import { hashToken } from "./seal";
import type { OpenShift, ThisDevice } from "./store";
import { openStored, recordOffline } from "./sync";

type Stored = { device?: ThisDevice; shift?: OpenShift };
type Open =
  { name: "verdict"; verdict: Verdict } | { name: "reason" } | { name: "exit"; person: Inside };

const big = "min-h-14 text-lg";

/**
 * The gate without a connection. It works from what the device stored, so everything it shows may have
 * changed, and it says so. Nothing here asks a household: a device cannot answer for one.
 */
export function OfflineGate() {
  const [stored, setStored] = useState<Stored>();
  const read = useCallback(
    () =>
      openStored()
        .catch((): Stored => ({}))
        .then(setStored),
    [],
  );
  useEffect(() => {
    void read();
  }, [read]);
  return (
    <main data-kind="society" className="mx-auto min-h-dvh max-w-3xl space-y-8 px-4 py-6">
      {stored && (
        <>
          <Connection unsent={stored.shift?.events.length ?? 0} />
          {stored.shift ? (
            <OfflineDesk shift={stored.shift} onRecorded={read} />
          ) : (
            <div className="space-y-2">
              <h1>You are offline</h1>
              <p className="max-w-prose">
                {stored.device
                  ? "Nothing is stored for a shift, so this device cannot check anyone. Write down who comes in and enter it later."
                  : "This device was not prepared to work without a connection."}
              </p>
            </div>
          )}
        </>
      )}
    </main>
  );
}

/** Looks every few seconds whether CommunityOS answers again. */
function Connection({ unsent }: { unsent: number }) {
  const [back, setBack] = useState(false);
  useEffect(() => {
    const look = () =>
      fetch("/api/v1/me", { method: "GET", cache: "no-store" })
        // Any answer of the API will do, also that the session is over.
        .then((answer) => setBack(answer.status < 500))
        .catch(() => setBack(false));
    void look();
    const timer = setInterval(look, 5_000);
    return () => clearInterval(timer);
  }, []);
  return (
    <div role="status">
      {back ? (
        <Notice>
          <p className="text-lg font-semibold">The connection is back.</p>
          {/* A full load: this page knows nothing of the rest of the application. */}
          {}
          <a href="/gate" className="link text-lg">
            {unsent > 0 ? "Go back to the gate and send what was recorded" : "Go back to the gate"}
          </a>
        </Notice>
      ) : (
        <Notice tone="warning">
          <p className="text-lg font-semibold">Working without a connection</p>
          <p>
            {unsent > 0 &&
              `${unsent === 1 ? "1 entry waits" : `${unsent} entries wait`} to be sent. `}
            A pass may have been cancelled since this device last had a connection.
          </p>
        </Notice>
      )}
    </div>
  );
}

const reasonForm = z.object({
  visitor_name: text(120),
  reason: text(500),
  party_size: headcount,
  registration: optionalText(20),
});

function OfflineDesk({ shift, onRecorded }: { shift: OpenShift; onRecorded: () => Promise<void> }) {
  const { bundle, events } = shift;
  const [open, setOpen] = useState<Open>();
  const [done, setDone] = useState<string>();
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const timer = setInterval(() => setNow(new Date()), 15_000);
    return () => clearInterval(timer);
  }, []);
  const state = bundleState(bundle, now);
  const inside = insideNow(bundle, events);

  const show = (dialog: Open) => {
    setDone(undefined);
    setOpen(dialog);
  };
  const close = () => setOpen(undefined);
  const record = async (event: Omit<OfflineEvent, "id" | "at">, message: string) => {
    await recordOffline({ id: crypto.randomUUID(), at: new Date().toISOString(), ...event });
    await onRecorded();
    close();
    setDone(message);
  };
  const check = async (code: Code) => {
    if ("code" in code) return setOpen({ name: "verdict", verdict: digitsOnly });
    const verdict = judge(bundle, events, await hashToken(code.token), new Date());
    show({ name: "verdict", verdict });
  };

  return (
    <>
      <div className="rounded-lg bg-primary px-6 py-5 text-white">
        <h1 className="text-4xl">{bundle.gate_name}</h1>
        <p className="text-lg">
          {bundle.guard_name}
          {state === "ready" && `. Passes can be checked until ${atTime(bundle.expires_at, now)}.`}
        </p>
      </div>
      <Done message={done} />
      <Panel className="space-y-6 p-4 sm:p-6">
        {state === "ready" ? (
          <CodeField
            label="QR code of the visitor"
            hint="Without a connection only the QR code can be checked, not the six digits."
            busy={false}
            onCode={check}
          />
        ) : (
          <Notice tone="error">
            {state === "wrong clock"
              ? "The clock of this device is wrong, so it cannot check any pass. Set the time right."
              : "What this device stored is out of date, so it can no longer check passes."}
          </Notice>
        )}
        <div className="border-t border-border pt-6">
          <p className="mb-3">
            Households cannot be asked now. Whoever has no valid QR code comes in only for a reason
            that you record.
          </p>
          <Button className={`${big} w-full`} onClick={() => show({ name: "reason" })}>
            Let in with a reason
          </Button>
        </div>
      </Panel>
      <Section title="Inside, as far as this device knows">
        <Panel>
          {inside.length === 0 ? (
            <Empty>No visitors are inside.</Empty>
          ) : (
            <ul className="divide-y divide-border">
              {inside.map((person) => (
                <li
                  key={person.key}
                  className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3"
                >
                  <div>
                    <p className="text-lg font-semibold">{person.name}</p>
                    <p className="text-muted-foreground">
                      {[person.units, people(person.party_size), atTime(person.since, now)]
                        .filter(Boolean)
                        .join(", ")}
                    </p>
                  </div>
                  <Button onClick={() => show({ name: "exit", person })}>
                    Record exit<span className="sr-only"> of {person.name}</span>
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </Panel>
      </Section>

      {open?.name === "verdict" && (
        <VerdictDialog
          verdict={open.verdict}
          onClose={close}
          onReason={() => show({ name: "reason" })}
          onExit={(person) => show({ name: "exit", person })}
          onEnter={(pass) =>
            record(
              {
                kind: "entered",
                credential_id: pass.credential_id,
                party_size: pass.party_size,
                registration: pass.registration,
              },
              `${pass.name} came in. This will be sent later.`,
            )
          }
        />
      )}
      {open?.name === "exit" && (
        <ActionDialog
          title={`${open.person.name} leaves?`}
          confirm="Record exit"
          tone="primary"
          onClose={close}
          onSave={() => record({ kind: "left", ...open.person.who }, `${open.person.name} left.`)}
        >
          <p>{open.person.units}</p>
        </ActionDialog>
      )}
      {open?.name === "reason" && (
        <FormDialog
          title="Let in with a reason"
          schema={reasonForm}
          defaults={{ visitor_name: "", reason: "", party_size: "1", registration: "" }}
          save="Let in"
          tone="danger"
          onClose={close}
          onSave={(values) =>
            record(
              { kind: "entered", ...values },
              `${values.visitor_name} came in. The supervisor will look at it.`,
            )
          }
        >
          {(form) => (
            <>
              <p>The supervisor sees this as soon as the connection is back.</p>
              <Input form={form} name="visitor_name" label="Who" />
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
      )}
    </>
  );
}

const digitsOnly: Verdict = { kind: "refused", why: "unknown" };

const whyNot = {
  unknown:
    "This device does not know the code. It may be six digits, too new, cancelled, or not for today.",
  used: "This pass was for one visit and has been used at this gate.",
  closed: "This pass is not valid at this time.",
};

function VerdictDialog({
  verdict,
  onEnter,
  onExit,
  onReason,
  onClose,
}: {
  verdict: Verdict;
  onEnter: (pass: Extract<Verdict, { kind: "open" }>["pass"]) => Promise<void>;
  onExit: (person: Inside) => void;
  onReason: () => void;
  onClose: () => void;
}) {
  if (verdict.kind === "open") {
    const { pass } = verdict;
    return (
      <ActionDialog
        title={pass.name}
        confirm="Let in"
        tone="primary"
        onClose={onClose}
        onSave={() => onEnter(pass)}
      >
        <p className="text-xl">
          <span className="font-semibold">{pass.units}</span>, {pass.host_names}
        </p>
        <p>
          {[visitPurposes[pass.purpose], people(pass.party_size), pass.registration]
            .filter(Boolean)
            .join(", ")}
        </p>
        <p>The pass was valid when this device last had a connection.</p>
      </ActionDialog>
    );
  }
  const inside = verdict.kind === "inside";
  return (
    <Dialog title={inside ? `${verdict.person.name} is inside` : "Not valid"} onClose={onClose}>
      <p className="text-lg">
        {inside ? `Came in at ${atTime(verdict.person.since)}.` : whyNot[verdict.why]}
      </p>
      <div className="mt-6 flex flex-wrap justify-end gap-3">
        <Button className={big} onClick={onClose}>
          Close
        </Button>
        {inside ? (
          <Button variant="primary" className={big} onClick={() => onExit(verdict.person)}>
            Record exit
          </Button>
        ) : (
          <Button className={big} onClick={onReason}>
            Let in with a reason
          </Button>
        )}
      </div>
    </Dialog>
  );
}
