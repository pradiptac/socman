"use client";

import { daysOf } from "@/features/visitors/schedule";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, ReasonDialog, TextArea } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Facts,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { people } from "@/features/gate/words";
import { Ask, useTemplates } from "@/features/letters/letters";
import { CodeDialog } from "@/features/visitors/code";
import { api, call, type GateCode } from "@/lib/api/client";
import { day, optionalText } from "@/lib/forms";
import { formatDateTime, today } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { nameList } from "./names";
import { WorkersField } from "./works";
import { hoursWords, workStatus } from "./words";

type Open =
  | {
      name:
        | "workers"
        | "withdraw"
        | "end"
        | "approve"
        | "decline"
        | "stop"
        | "last-day"
        | "new-code"
        | "letter";
    }
  | { name: "code"; code: GateCode };

export function WorkDetails({ id }: { id: string }) {
  const { me, may, can } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const params = { path: { workId: id } };
  const query = useQuery({
    queryKey: ["work", id],
    queryFn: async () => (await call(api.GET("/works/{workId}", { params }))).data,
  });
  const letters = may("society.letter.request");
  const templates = useTemplates(letters);
  const permission = (templates.data ?? []).filter(
    (one) => one.status === "active" && one.kind === "permission",
  );
  return (
    <Loaded query={query}>
      {(work) => {
        const [words, waits] = workStatus[work.status];
        const acts = !me.context.read_only;
        const changes = work.can_change && acts;
        const decides = work.can_decide && acts;
        const days = daysOf(work);
        return (
          <>
            <PageHeader
              title={work.title}
              intro={work.unit_code}
              action={
                <div className="flex flex-wrap gap-3">
                  {changes && work.status === "asked" && (
                    <Button onClick={() => show({ name: "withdraw" })}>{t("Take it back")}</Button>
                  )}
                  {changes && work.status === "approved" && (
                    <Button onClick={() => show({ name: "end" })}>
                      {t("The work is finished")}
                    </Button>
                  )}
                  {decides && work.status === "asked" && (
                    <>
                      <Button onClick={() => show({ name: "decline" })}>{t("Do not allow")}</Button>
                      <Button
                        variant="primary"
                        disabled={!work.hours}
                        onClick={() => show({ name: "approve" })}
                      >
                        {t("Allow the work")}
                      </Button>
                    </>
                  )}
                  {decides && (work.status === "approved" || work.status === "over") && (
                    <Button onClick={() => show({ name: "last-day" })}>
                      {t("Change the last day")}
                    </Button>
                  )}
                  {decides && work.status === "approved" && (
                    <Button variant="danger" onClick={() => show({ name: "stop" })}>
                      {t("Stop the work")}
                    </Button>
                  )}
                </div>
              }
            />
            <Done message={done} />
            <div className="space-y-10">
              <div className="space-y-4">
                <Badge attention={waits}>{words}</Badge>
                {decides && work.status === "asked" && !work.hours && (
                  <Notice tone="warning">
                    {t("Set the hours for work first. They go for the whole society.")}{" "}
                    <Link href="/works" className="link">
                      {t("Hours for work")}
                    </Link>
                  </Notice>
                )}
                {work.answer && (
                  <Notice tone={work.status === "declined" ? "warning" : "info"}>
                    {t("The office writes: {answer}", { answer: work.answer })}
                  </Notice>
                )}
                {work.stop_reason && (
                  <Notice tone="warning">
                    {t("The office stopped the work: {reason}", { reason: work.stop_reason })}
                  </Notice>
                )}
                <Facts
                  items={(
                    [
                      [t("Days"), days],
                      [t("Hours"), work.hours && hoursWords(work.hours)],
                      [t("Company"), work.company],
                      [t("Entered"), by(work.asked_by_name, work.asked_at)],
                      [t("Decided"), work.decided_at && by(work.decided_by, work.decided_at)],
                      [t("Ended"), work.ended_at && by(work.ended_by, work.ended_at)],
                    ] as [string, string | null][]
                  ).filter((fact): fact is [string, string] => !!fact[1])}
                />
                {work.details && <Prose>{work.details}</Prose>}
              </div>
              <Section
                title={t("Who may come in")}
                action={
                  changes && (
                    <div className="flex flex-wrap gap-3">
                      {work.status === "approved" && may("visitor.pass.create") && (
                        <Button onClick={() => show({ name: "new-code" })}>
                          {t("Code for the gate")}
                        </Button>
                      )}
                      <Button onClick={() => show({ name: "workers" })}>
                        {t("Change the names")}
                      </Button>
                    </div>
                  )
                }
              >
                <Panel>
                  {work.workers.length === 0 ? (
                    <Empty>{t("No worker is named yet, so the guard lets nobody in.")}</Empty>
                  ) : (
                    <ul className="divide-y divide-border">
                      {work.workers.map((name) => (
                        <li key={name} className="px-4 py-2 break-words">
                          {name}
                        </li>
                      ))}
                    </ul>
                  )}
                </Panel>
                {work.status === "approved" && (
                  <p className="mt-2 text-sm text-muted-foreground">
                    {t("The guard has this list and ticks who comes and who leaves.")}
                  </p>
                )}
              </Section>
              {work.visits.length > 0 && (
                <Section title={t("When workers came")}>
                  <Panel>
                    <ul className="divide-y divide-border">
                      {work.visits.map((visit) => (
                        <li key={visit.visit_id} className="px-4 py-2">
                          {formatDateTime(visit.entered_at)}
                          <span className="text-sm text-muted-foreground">
                            {", "}
                            {people(visit.party_size)},{" "}
                            {visit.left_at
                              ? t("left {when}", { when: formatDateTime(visit.left_at) })
                              : t("still inside")}
                          </span>
                        </li>
                      ))}
                    </ul>
                  </Panel>
                </Section>
              )}
              {letters && permission.length > 0 && work.status === "approved" && (
                <Section title={t("Letter")}>
                  <p className="mb-3 max-w-prose">
                    {t("The society can write a letter that this work is allowed.")}
                  </p>
                  <Button onClick={() => show({ name: "letter" })}>
                    {can("society.letter.manage") ? t("Write a letter") : t("Ask for a letter")}
                  </Button>
                </Section>
              )}
            </div>
            {open?.name === "letter" && (
              <Ask
                office={can("society.letter.manage")}
                templates={permission}
                about={{
                  unit: { id: work.unit_id, code: work.unit_code },
                  details: [work.title, work.company, days, work.hours && hoursWords(work.hours)]
                    .filter(Boolean)
                    .join("\n"),
                }}
                onClose={close}
              />
            )}
            {open?.name === "workers" && (
              <FormDialog
                title={t("Who may come in")}
                schema={z.object({ workers: nameList(30) })}
                defaults={{ workers: work.workers.join("\n") }}
                save={t("Save")}
                onClose={close}
                onSave={async ({ workers }) => {
                  await call(
                    api.PUT("/works/{workId}/workers", { params, body: { names: workers } }),
                  );
                  await finish(t("The names were saved. The guard sees them at once."));
                }}
              >
                {(form) => <WorkersField form={form} />}
              </FormDialog>
            )}
            {open?.name === "approve" && (
              <FormDialog
                title={t("Allow this work?")}
                schema={z.object({ answer: optionalText(1000) })}
                defaults={{ answer: "" }}
                save={t("Allow the work")}
                onClose={close}
                onSave={async (body) => {
                  await call(api.POST("/works/{workId}/approve", { params, body }));
                  await finish(
                    t("The work is allowed. The home was told, and the guard has the names."),
                  );
                }}
              >
                {(form) => (
                  <>
                    <p>
                      {t("The guard lets in the named workers: {when}.", {
                        when: [days, work.hours && hoursWords(work.hours)]
                          .filter(Boolean)
                          .join(", "),
                      })}
                    </p>
                    <TextArea
                      form={form}
                      name="answer"
                      label={t("What the home has to keep to (optional)")}
                      rows={3}
                    />
                  </>
                )}
              </FormDialog>
            )}
            {open?.name === "decline" && (
              <ReasonDialog
                title={t("Do not allow this work?")}
                confirm={t("Do not allow")}
                onClose={close}
                onSave={async (answer) => {
                  await call(api.POST("/works/{workId}/decline", { params, body: { answer } }));
                  await finish(t("The work is not allowed. The home was told why."));
                }}
              >
                <p>{t("The home reads your reason, and can enter the work again.")}</p>
              </ReasonDialog>
            )}
            {open?.name === "stop" && (
              <ReasonDialog
                title={t("Stop this work?")}
                confirm={t("Stop the work")}
                onClose={close}
                onSave={async (reason) => {
                  await call(api.POST("/works/{workId}/stop", { params, body: { reason } }));
                  await finish(t("The work was stopped. The home was told why."));
                }}
              >
                <p>
                  {t(
                    "From now on no worker comes in. Whoever is inside can leave. To go on, the home enters the work again.",
                  )}
                </p>
              </ReasonDialog>
            )}
            {open?.name === "last-day" && (
              <FormDialog
                title={t("Change the last day")}
                schema={z.object({ last_day: day })}
                defaults={{ last_day: work.last_day }}
                save={t("Save")}
                onClose={close}
                onSave={async (body) => {
                  await call(api.PUT("/works/{workId}/last-day", { params, body }));
                  await finish(t("The last day was changed. The home was told."));
                }}
              >
                {(form) => (
                  <Input
                    form={form}
                    name="last_day"
                    type="date"
                    min={today()}
                    label={t("Last day")}
                  />
                )}
              </FormDialog>
            )}
            {open?.name === "withdraw" && (
              <ActionDialog
                title={t("Take this back?")}
                confirm={t("Take it back")}
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/works/{workId}/withdraw", { params }));
                  await finish(t("The office need not decide this any more."));
                }}
              >
                <p>{t("You can enter it again at any time.")}</p>
              </ActionDialog>
            )}
            {open?.name === "end" && (
              <ActionDialog
                title={t("Is the work finished?")}
                confirm={t("It is finished")}
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/works/{workId}/end", { params }));
                  await finish(t("The work is finished. The guard lets no more workers in."));
                }}
              >
                <p>{t("From now on no worker comes in. Whoever is inside can leave.")}</p>
              </ActionDialog>
            )}
            {open?.name === "new-code" && (
              <ActionDialog
                title={t("Make a code for the workers?")}
                confirm={t("Make a code")}
                tone="primary"
                onClose={close}
                onSave={async () => {
                  const { data } = await call(
                    api.POST("/visitor-passes/{passId}/code", {
                      params: { path: { passId: work.pass_id! } },
                    }),
                  );
                  await finish("", { name: "code", code: data });
                }}
              >
                <p>
                  {t(
                    "They can show it at the gate. It also works without one: the guard finds the work in a list. An earlier code stops working.",
                  )}
                </p>
              </ActionDialog>
            )}
            {open?.name === "code" && (
              <CodeDialog
                code={open.code}
                name={work.title}
                about={t("Work in {unit} at {society}: {days}.", {
                  unit: work.unit_code,
                  society: me.context.society_name,
                  days,
                })}
                onClose={close}
              />
            )}
          </>
        );
      }}
    </Loaded>
  );
}

const by = (name: string | null, when: string) =>
  t("{name}, {when}", { name, when: formatDateTime(when) });
