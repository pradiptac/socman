"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, ReasonDialog, TextArea } from "@/components/forms";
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
import { api, call, type OpenMatters } from "@/lib/api/client";
import { optionalText } from "@/lib/forms";
import { formatDate, formatDateTime, formatDay, formatMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { handoverStatus } from "./words";

export function HandoverDetails({ id }: { id: string }) {
  const { me, can } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{
    name: "hand_over" | "accept" | "cancel";
  }>();
  const params = { path: { handoverId: id } };
  const query = useQuery({
    queryKey: ["handover", id],
    queryFn: async () => (await call(api.GET("/handovers/{handoverId}", { params }))).data,
  });
  const acts = !me.context.read_only;
  return (
    <Loaded query={query}>
      {(one) => {
        const [words, waits] = handoverStatus[one.status];
        return (
          <>
            <PageHeader
              title={one.office}
              intro={t("From {from} to {to}", { from: one.from, to: one.to })}
              action={
                acts && (
                  <div className="flex flex-wrap gap-3">
                    {one.can_cancel && (
                      <Button onClick={() => show({ name: "cancel" })}>{t("Stop it")}</Button>
                    )}
                    {one.can_hand_over && (
                      <Button variant="primary" onClick={() => show({ name: "hand_over" })}>
                        {t("Hand over")}
                      </Button>
                    )}
                    {one.can_accept && (
                      <Button variant="primary" onClick={() => show({ name: "accept" })}>
                        {t("I take it over")}
                      </Button>
                    )}
                  </div>
                )
              }
            />
            <Done message={done} />
            <div className="space-y-10">
              <div className="space-y-4">
                <Badge attention={waits}>{words}</Badge>
                <Facts
                  items={[
                    [t("Started"), formatDateTime(one.started_at)],
                    ...(one.handed_over_at
                      ? [
                          [
                            t("Handed over"),
                            t("{name}, {when}", {
                              name: one.handed_over_by,
                              when: formatDateTime(one.handed_over_at),
                            }),
                          ] as [string, string],
                        ]
                      : []),
                    ...(one.accepted_at
                      ? [
                          [
                            t("Taken over"),
                            t("{name}, {when}", {
                              name: one.to,
                              when: formatDateTime(one.accepted_at),
                            }),
                          ] as [string, string],
                        ]
                      : []),
                  ]}
                />
                {one.cancel_reason && (
                  <Notice tone="warning">
                    {t("It was stopped: {reason}", { reason: one.cancel_reason })}
                  </Notice>
                )}
                {one.words && <Said by={one.handed_over_by} words={one.words} />}
                {one.accepted_words && <Said by={one.to} words={one.accepted_words} />}
                {one.status !== "cancelled" && (
                  <Notice tone="info">
                    {t("The rights of both stay as they are. Nobody is locked out by this.")}{" "}
                    {can("iam.membership.view") && (
                      <Link href="/people" className="link">
                        {t("Change who may do what")}
                      </Link>
                    )}
                  </Notice>
                )}
              </div>
              {one.content && <Open matters={one.content} now={one.status === "started"} />}
            </div>
            {open?.name === "hand_over" && (
              <FormDialog
                title={t("Hand over {office}", { office: one.office })}
                schema={z.object({ words: optionalText(4000) })}
                defaults={{ words: "" }}
                save={t("Hand over")}
                onClose={close}
                onSave={async (body) => {
                  await call(api.POST("/handovers/{handoverId}/hand-over", { params, body }));
                  await finish(t("{name} was told, and confirms it next.", { name: one.to }));
                }}
              >
                {(form) => (
                  <>
                    <p>{t("What is open now is kept with it, so that both have the same list.")}</p>
                    <TextArea
                      form={form}
                      name="words"
                      label={t("What the next one should know (optional)")}
                      hint={t(
                        "Where keys and papers are, for example. Never write passwords here.",
                      )}
                      rows={5}
                    />
                  </>
                )}
              </FormDialog>
            )}
            {open?.name === "accept" && (
              <FormDialog
                title={t("Take over {office}", { office: one.office })}
                schema={z.object({ words: optionalText(4000) })}
                defaults={{ words: "" }}
                save={t("I take it over")}
                onClose={close}
                onSave={async (body) => {
                  await call(api.POST("/handovers/{handoverId}/accept", { params, body }));
                  await finish(t("You have taken over this office."));
                }}
              >
                {(form) => (
                  <>
                    <p>
                      {t("You confirm that you have read the list and received what it names.")}
                    </p>
                    <TextArea
                      form={form}
                      name="words"
                      label={t("What is missing or different (optional)")}
                      rows={4}
                    />
                  </>
                )}
              </FormDialog>
            )}
            {open?.name === "cancel" && (
              <ReasonDialog
                title={t("Stop handing over?")}
                confirm={t("Stop it")}
                onClose={close}
                onSave={async (reason) => {
                  await call(
                    api.POST("/handovers/{handoverId}/cancel", { params, body: { reason } }),
                  );
                  await finish(t("It was stopped."));
                }}
              >
                <p>{t("You can start it again with the right people.")}</p>
              </ReasonDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}

function Said({ by, words }: { by: string | null; words: string }) {
  return (
    <div>
      <p className="text-sm text-muted-foreground">{t("{name} writes:", { name: by })}</p>
      <Prose>{words}</Prose>
    </div>
  );
}

/** Null is not the same as nothing: then the person who handed over could not see that part. */
function Open({ matters, now }: { matters: OpenMatters; now: boolean }) {
  const unseen = (
    <Empty>{t("This part was not open to the person who hands over, or is not to you.")}</Empty>
  );
  const partly = (part: OpenMatters["partly"][number]) =>
    matters.partly.includes(part) && (
      <p className="border-t border-border px-4 py-2 text-sm text-muted-foreground">
        {t("There may be more: the person who hands over sees only a part of this.")}
      </p>
    );
  return (
    <>
      <p className="max-w-prose text-muted-foreground">
        {now ? t("This is open today:") : t("This was open when it was handed over:")}
      </p>
      <Section title={t("Waiting for a decision")}>
        <Panel>
          {!matters.approvals ? (
            unseen
          ) : matters.approvals.length === 0 ? (
            <Empty>{t("Nothing waits for a decision.")}</Empty>
          ) : (
            <ul className="divide-y divide-border">
              {matters.approvals.map((one, index) => (
                <li key={index} className="px-4 py-2">
                  {one.summary}
                  <span className="text-sm text-muted-foreground">
                    {t(", since {date}", { date: formatDate(one.since) })}
                  </span>
                </li>
              ))}
            </ul>
          )}
          {matters.approvals && partly("approvals")}
        </Panel>
      </Section>
      {matters.tasks && (
        <Section title={t("Tasks of the one who leaves")}>
          <Panel>
            {matters.tasks.length === 0 ? (
              <Empty>{t("They have no open task.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {matters.tasks.map((one, index) => (
                  <li key={index} className="flex flex-wrap justify-between gap-x-6 px-4 py-2">
                    {one.title}
                    <span>{t("until {day}", { day: formatDay(one.due_on) })}</span>
                  </li>
                ))}
              </ul>
            )}
          </Panel>
        </Section>
      )}
      <Section title={t("Contracts that end within 90 days")}>
        <Panel>
          {!matters.contracts ? (
            unseen
          ) : matters.contracts.length === 0 ? (
            <Empty>{t("No contract ends soon.")}</Empty>
          ) : (
            <ul className="divide-y divide-border">
              {matters.contracts.map((one, index) => (
                <li key={index} className="flex flex-wrap justify-between gap-x-6 px-4 py-2">
                  {one.name}
                  <span>{t("ends on {date}", { date: formatDay(one.ends_on) })}</span>
                </li>
              ))}
            </ul>
          )}
          {matters.contracts && partly("contracts")}
        </Panel>
      </Section>
      <Section title={t("Money in bank and cash")}>
        <Panel>
          {!matters.money ? (
            <Empty>{t("The accounts are not open to one of you, so this is not shown.")}</Empty>
          ) : matters.money.length === 0 ? (
            <Empty>{t("The society keeps no accounts here.")}</Empty>
          ) : (
            <ul className="divide-y divide-border">
              {matters.money.map((one, index) => (
                <li key={index} className="flex flex-wrap justify-between gap-x-6 px-4 py-2">
                  <span>
                    <strong>{one.name}</strong>
                    <span className="block text-sm text-muted-foreground">
                      {one.compared_until
                        ? t("compared with the bank until {date}", {
                            date: formatDay(one.compared_until),
                          })
                        : t("never compared with the bank or counted")}
                    </span>
                  </span>
                  <span className="font-semibold">
                    {formatMoney(one.balance_minor, matters.currency)}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </Panel>
      </Section>
      {matters.open_requests !== null && (
        <Section title={t("Open requests of residents")}>
          <p className="text-lg font-semibold">{String(matters.open_requests)}</p>
        </Section>
      )}
      <Section title={t("Who can sign in, and as what")}>
        <Panel>
          <ul className="divide-y divide-border">
            {matters.access.map((one) => (
              <li key={one.user_id} className="flex flex-wrap justify-between gap-x-6 px-4 py-2">
                <strong>{one.name}</strong>
                <span>{one.roles}</span>
              </li>
            ))}
          </ul>
          {matters.access.length === 0 && <Empty>{t("Nobody of them has a role here.")}</Empty>}
          {partly("access")}
        </Panel>
      </Section>
    </>
  );
}
