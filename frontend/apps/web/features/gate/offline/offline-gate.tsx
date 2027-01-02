"use client";

import { useCallback, useEffect, useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, TextArea } from "@/components/forms";
import { Button, Dialog, Empty, Notice, Panel, Section } from "@/components/ui";
import type { OfflineEvent } from "@/lib/api/client";
import { headcount, optionalText, text } from "@/lib/forms";
import { t } from "@/lib/language";

import { CodeField, type Code } from "../code-field";
import { atTime, people, visitPurposes } from "../words";
import { Names, ticked } from "../group";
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
              <h1>{t("You are offline")}</h1>
              <p className="max-w-prose">
                {stored.device
                  ? t(
                      "Nothing is stored for a shift, so this device cannot check anyone. Write down who comes in and enter it later.",
                    )
                  : t("This device was not prepared to work without a connection.")}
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
          <p className="text-lg font-semibold">{t("The connection is back.")}</p>
          {/* A full load: this page knows nothing of the rest of the application. */}
          {}
          <a href="/gate" className="link text-lg">
            {unsent > 0
              ? t("Go back to the gate and send what was recorded")
              : t("Go back to the gate")}
          </a>
        </Notice>
      ) : (
        <Notice tone="warning">
          <p className="text-lg font-semibold">{t("Working without a connection")}</p>
          <p>
            {t("{unsent}A pass may have been cancelled since this device last had a connection.", {
              unsent:
                unsent > 0 &&
                t("{value} to be sent.", {
                  value: unsent === 1 ? t("1 entry waits") : t("{unsent} entries wait", { unsent }),
                }) + " ",
            })}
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
          {state === "ready" &&
            t(". Passes can be checked until {value}.", { value: atTime(bundle.expires_at, now) })}
        </p>
      </div>
      <Done message={done} />
      <Panel className="space-y-6 p-4 sm:p-6">
        {state === "ready" ? (
          <CodeField
            label={t("QR code of the visitor")}
            hint={t("Without a connection only the QR code can be checked, not the six digits.")}
            busy={false}
            onCode={check}
          />
        ) : (
          <Notice tone="error">
            {state === "wrong clock"
              ? t(
                  "The clock of this device is wrong, so it cannot check any pass. Set the time right.",
                )
              : t("What this device stored is out of date, so it can no longer check passes.")}
          </Notice>
        )}
        <div className="border-t border-border pt-6">
          <p className="mb-3">
            {t(
              "Households cannot be asked now. Whoever has no valid QR code comes in only for a reason that you record.",
            )}
          </p>
          <Button className={`${big} w-full`} onClick={() => show({ name: "reason" })}>
            {t("Let in with a reason")}
          </Button>
        </div>
      </Panel>
      <Section title={t("Inside, as far as this device knows")}>
        <Panel>
          {inside.length === 0 ? (
            <Empty>{t("No visitors are inside.")}</Empty>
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
                    {t("Record exit")}
                    <span className="sr-only"> {t("of {name}", { name: person.name })}</span>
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
          onEnter={(pass, people) =>
            record(
              {
                kind: "entered",
                credential_id: pass.credential_id,
                party_size: people?.length ?? pass.party_size,
                people,
                registration: pass.registration,
              },
              t("{name} came in. This will be sent later.", { name: pass.name }),
            )
          }
        />
      )}
      {open?.name === "exit" && (open.person.people?.length ?? 0) > 1 && (
        <FormDialog
          title={t("{name} leaves?", { name: open.person.name })}
          schema={z.object({ people: ticked })}
          defaults={{ people: [] }}
          save={t("Record exit")}
          onClose={close}
          onSave={({ people }) =>
            record(
              { kind: "left", ...open.person.who, people },
              people.length === 1
                ? t("One person of “{name}” left.", { name: open.person.name })
                : t("{count} people of “{name}” left.", {
                    count: people.length,
                    name: open.person.name,
                  }),
            )
          }
        >
          {(form) => (
            <>
              <p>{open.person.units}</p>
              <Names form={form} label={t("Who leaves?")} names={open.person.people!} />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "exit" && (open.person.people?.length ?? 0) <= 1 && (
        <ActionDialog
          title={t("{name} leaves?", { name: open.person.name })}
          confirm={t("Record exit")}
          tone="primary"
          onClose={close}
          onSave={() =>
            record(
              {
                kind: "left",
                ...open.person.who,
                people: open.person.people?.map((one) => one.id),
              },
              t("{name} left.", { name: open.person.name }),
            )
          }
        >
          <p>
            {[open.person.units, ...(open.person.people ?? []).map((one) => one.name)]
              .filter(Boolean)
              .join(", ")}
          </p>
        </ActionDialog>
      )}
      {open?.name === "reason" && (
        <FormDialog
          title={t("Let in with a reason")}
          schema={reasonForm}
          defaults={{ visitor_name: "", reason: "", party_size: "1", registration: "" }}
          save={t("Let in")}
          tone="danger"
          onClose={close}
          onSave={(values) =>
            record(
              { kind: "entered", ...values },
              t("{visitor_name} came in. The supervisor will look at it.", {
                visitor_name: values.visitor_name,
              }),
            )
          }
        >
          {(form) => (
            <>
              <p>{t("The supervisor sees this as soon as the connection is back.")}</p>
              <Input form={form} name="visitor_name" label={t("Who")} />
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
      )}
    </>
  );
}

const digitsOnly: Verdict = { kind: "refused", why: "unknown" };

const whyNot = {
  get unknown() {
    return t(
      "This device does not know the code. It may be six digits, too new, cancelled, or not for today.",
    );
  },
  get used() {
    return t("This pass was for one visit and has been used at this gate.");
  },
  get closed() {
    return t("This pass is not valid at this time.");
  },
  get nobody() {
    return t("There is no name on the list, so nobody can come in.");
  },
};

function VerdictDialog({
  verdict,
  onEnter,
  onExit,
  onReason,
  onClose,
}: {
  verdict: Verdict;
  onEnter: (pass: Extract<Verdict, { kind: "open" }>["pass"], people?: string[]) => Promise<void>;
  onExit: (person: Inside) => void;
  onReason: () => void;
  onClose: () => void;
}) {
  if (verdict.kind === "open") {
    const { pass } = verdict;
    if (pass.people) {
      return (
        <FormDialog
          title={pass.name}
          schema={z.object({ people: ticked })}
          defaults={{ people: [] }}
          save={t("Let in")}
          onClose={onClose}
          onSave={({ people }) => onEnter(pass, people)}
        >
          {(form) => (
            <>
              <p className="text-xl">
                <span className="font-semibold">{pass.units}</span>, {pass.host_names}
              </p>
              <Names form={form} label={t("Who has come?")} names={pass.people!} />
              <p>{t("The pass was valid when this device last had a connection.")}</p>
            </>
          )}
        </FormDialog>
      );
    }
    return (
      <ActionDialog
        title={pass.name}
        confirm={t("Let in")}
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
        <p>{t("The pass was valid when this device last had a connection.")}</p>
      </ActionDialog>
    );
  }
  const inside = verdict.kind === "inside";
  return (
    <Dialog
      title={inside ? t("{name} is inside", { name: verdict.person.name }) : t("Not valid")}
      onClose={onClose}
    >
      <p className="text-lg">
        {inside
          ? t("Came in at {value}.", { value: atTime(verdict.person.since) })
          : whyNot[verdict.why]}
      </p>
      <div className="mt-6 flex flex-wrap justify-end gap-3">
        <Button className={big} onClick={onClose}>
          {t("Close")}
        </Button>
        {inside ? (
          <Button variant="primary" className={big} onClick={() => onExit(verdict.person)}>
            {t("Record exit")}
          </Button>
        ) : (
          <Button className={big} onClick={onReason}>
            {t("Let in with a reason")}
          </Button>
        )}
      </div>
    </Dialog>
  );
}
