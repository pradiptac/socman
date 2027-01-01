"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useEffect, useId, useState } from "react";

import { Moment, Timeline } from "@/components/timeline";
import { Done } from "@/components/forms";
import {
  Button,
  Facts,
  Field,
  FormError,
  Loaded,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { api, call, errorMessage, type Ticket } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { Photos } from "./photos";
import { MaintenanceTabs } from "./tabs";
import { TicketDialog, type Step } from "./ticket-steps";
import { TicketState } from "./tickets";
import { draftKey, readDraft, saveDraft, useDraft } from "./use-draft";
import { happened, numbered, timing, whereOf } from "./words";
import { WorkDone } from "./work-done";

export function TicketDetails({ id }: { id: string }) {
  const { me, can } = useCurrent();
  const query = useQuery({
    queryKey: ["ticket", id],
    queryFn: async () =>
      (await call(api.GET("/tickets/{ticketId}", { params: { path: { ticketId: id } } }))).data,
  });
  const { open, done, show, close, finish } = useDialogs<Step>();
  return (
    <>
      <MaintenanceTabs />
      <Loaded query={query}>
        {(ticket) => {
          const may = (action: Ticket["actions"][number]) =>
            !me.context.read_only && ticket.actions.includes(action);
          const home = ticket.asset_id && ticket.work && can("maintenance.asset.view");
          return (
            <>
              <PageHeader
                title={ticket.title}
                intro={
                  <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <TicketState ticket={ticket} /> {numbered(ticket)}, {ticket.category_name}
                    {ticket.subcategory_name && `: ${ticket.subcategory_name}`}
                  </span>
                }
              />
              <Done message={done} />
              <div className="space-y-10">
                {ticket.for_resident && ticket.yours && may("close") && (
                  <Solved ticket={ticket} onShow={(name) => show({ name })} />
                )}
                <Panel className="space-y-5 p-6">
                  <Facts
                    items={[
                      [
                        ticket.done_at || ticket.ended_at ? t("Result") : t("What is next"),
                        timing(ticket),
                      ],
                      ...fact(t("Who works on it"), ticket.assignee_name),
                      ...fact(t("Team"), ticket.work && ticket.department_name),
                      ...fact(
                        t("Where"),
                        home ? (
                          <>
                            {whereOf({ ...ticket, asset_name: null })}{" "}
                            <Link href={`/equipment/${ticket.asset_id}`} className="link">
                              {ticket.asset_name}
                            </Link>
                          </>
                        ) : (
                          whereOf(ticket)
                        ),
                      ),
                      ...fact(t("Asked by"), ticket.created_by_name),
                      ...fact(
                        ticket.yours ? t("How to reach you") : t("How to reach them"),
                        ticket.contact,
                      ),
                      ...fact(
                        t("Rating"),
                        ticket.rating && t("{rating} of 5", { rating: ticket.rating }),
                      ),
                    ]}
                  />
                  {ticket.description && <Prose>{ticket.description}</Prose>}
                  <Steps ticket={ticket} may={may} onShow={show} />
                </Panel>
                <Photos ticketId={id} mayAdd={may("comment")} own={ticket.yours} />
                {ticket.work && (
                  <WorkDone ticket={ticket} work={ticket.work} may={may} onShow={show} />
                )}
                <History ticket={ticket} mayWrite={may("comment")} mayNote={may("note")} />
              </div>
              {open && <TicketDialog step={open} ticket={ticket} onClose={close} onDone={finish} />}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

const fact = (label: string, value: React.ReactNode): [string, React.ReactNode][] =>
  value ? [[label, value]] : [];

/** The one question that the resident answers, before everything else on the page. */
function Solved({
  ticket,
  onShow,
}: {
  ticket: Ticket;
  onShow: (step: "close" | "reopen") => void;
}) {
  const id = useId();
  return (
    <section
      aria-labelledby={id}
      className="space-y-3 rounded-xl border border-warning bg-warning-soft p-4 sm:p-6"
    >
      <h2 id={id}>{t("Is it solved?")}</h2>
      {ticket.closes_at && (
        <p>
          {t("The request closes by itself on {closes_at} if you do not answer.", {
            closes_at: formatDateTime(ticket.closes_at),
          })}
        </p>
      )}
      <div className="flex flex-wrap gap-3">
        <Button variant="primary" onClick={() => onShow("close")}>
          {t("Yes, it is solved")}
        </Button>
        <Button onClick={() => onShow("reopen")}>{t("No, it is not")}</Button>
      </div>
    </section>
  );
}

/** What the reader can do with the request now. The most likely step stands out. */
function Steps({
  ticket,
  may,
  onShow,
}: {
  ticket: Ticket;
  may: (action: Ticket["actions"][number]) => boolean;
  onShow: (step: Step) => void;
}) {
  const { me } = useCurrent();
  const asks = ticket.for_resident && ticket.yours; // Has its own question above.
  const steps: [boolean, Step["name"], string][] = [
    [may("complete"), "complete", t("Finish work")],
    [may("start"), "start", t("Start work")],
    [
      may("assign"),
      "assign",
      ticket.assignee_id ? t("Give to someone else") : t("Choose who does it"),
    ],
    [may("close") && !asks, "close", t("Confirm that it is solved")],
    [
      may("reopen") && !(asks && may("close")),
      "reopen",
      ticket.status === "closed" ? t("Open again") : t("It is not solved"),
    ],
    [may("change"), "change", t("Change")],
    [may("cancel"), "cancel", t("Cancel request")],
  ];
  const possible = steps.filter(([shown]) => shown);
  // Work of someone else is not what a supervisor starts first.
  const mine = ticket.assignee_id === me.user.id;
  const first = possible.find(
    ([, name]) =>
      (mine && (name === "complete" || name === "start")) ||
      (name === "assign" && ticket.status === "open") ||
      name === "close",
  )?.[1];
  if (possible.length === 0) return null;
  return (
    <div className="flex flex-wrap gap-3">
      {possible.map(([, name, words]) => (
        <Button
          key={name}
          variant={name === first ? "primary" : "secondary"}
          onClick={() => onShow({ name } as Step)}
        >
          {words}
        </Button>
      ))}
    </div>
  );
}

function History({
  ticket,
  mayWrite,
  mayNote,
}: {
  ticket: Ticket;
  mayWrite: boolean;
  mayNote: boolean;
}) {
  return (
    <Section title={t("What happened")}>
      <Panel>
        <Timeline>
          <Entry
            who={ticket.created_by_name}
            words={t("sent the request")}
            at={ticket.created_at}
          />
          {ticket.updates.map((update) => (
            <Entry
              key={update.id}
              who={update.actor_name}
              words={happened(update)}
              at={update.created_at}
              text={update.text}
              inside={update.kind === "note"}
            />
          ))}
        </Timeline>
        {(mayWrite || mayNote) && <Write ticket={ticket} mayNote={mayNote} />}
      </Panel>
    </Section>
  );
}

function Entry({
  who,
  words,
  at,
  text,
  inside = false,
}: {
  who: string | null;
  words: string;
  at: string;
  text?: string | null;
  inside?: boolean;
}) {
  return (
    <Moment className={`space-y-1 ${inside ? "-mt-2 rounded-lg bg-muted px-3 py-2" : ""}`}>
      <p className="text-sm text-muted-foreground">
        {who ? (
          <>
            <span className="font-medium text-foreground">{who}</span> {words}
          </>
        ) : (
          words.charAt(0).toUpperCase() + words.slice(1)
        )}
        , {formatDateTime(at)}
      </p>
      {text && <Prose>{text}</Prose>}
    </Moment>
  );
}

/** The text stays on the device until it was sent, for basements and lift shafts without a signal. */
function Write({ ticket, mayNote }: { ticket: Ticket; mayNote: boolean }) {
  const { me } = useCurrent();
  const client = useQueryClient();
  const key = draftKey(me.user.id, ticket.id, "comment");
  const [text, setText] = useState("");
  const [internal, setInternal] = useState(false);
  const [restored, setRestored] = useState(false);
  useEffect(() => {
    // Read here and not while rendering: the server has no drafts.
    const draft = readDraft(key);
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (draft) setText(draft);
    setRestored(true);
  }, [key]);
  useDraft(key, text, restored);
  const send = useMutation({
    mutationFn: () =>
      call(
        api.POST("/tickets/{ticketId}/comments", {
          params: { path: { ticketId: ticket.id } },
          body: { text, internal },
        }),
      ),
    onSuccess: () => {
      saveDraft(key, "");
      setText("");
      return client.invalidateQueries();
    },
  });
  return (
    <form
      className="space-y-3 border-t border-border p-4"
      onSubmit={(event) => {
        event.preventDefault();
        if (text.trim() && !send.isPending) send.mutate();
      }}
    >
      <FormError message={send.error ? errorMessage(send.error) : undefined} />
      <Field label={ticket.yours ? t("Write to the team") : t("Write something")}>
        {(props) => (
          <textarea
            rows={3}
            maxLength={5000}
            {...props}
            value={text}
            onChange={(event) => setText(event.target.value)}
          />
        )}
      </Field>
      <div className="flex flex-wrap items-center justify-between gap-3">
        {mayNote ? (
          <label className="flex min-h-8 items-center gap-2">
            <input
              type="checkbox"
              className="size-5 accent-primary"
              checked={internal}
              onChange={(event) => setInternal(event.target.checked)}
            />
            {t("Only the team can read it")}
          </label>
        ) : (
          <span />
        )}
        <Button type="submit" busy={send.isPending} disabled={!text.trim()}>
          {t("Send")}
        </Button>
      </div>
    </form>
  );
}
