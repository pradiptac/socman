"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, ReasonDialog } from "@/components/forms";
import { Badge, Button, Loaded, Notice, PageHeader, Panel, Prose, Section } from "@/components/ui";
import { RulesFirst } from "@/features/house-rules/rules";
import { api, call, type Poll, type PollYours } from "@/lib/api/client";
import { day } from "@/lib/forms";
import { formatDay } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { AnswerForm } from "./answer";
import { PollForm } from "./poll-form";
import { Names, QuestionResult } from "./result";
import { answersWords, askedWords, kindWords, statusWords } from "./words";

const extension = z.object({ last_day: day });

export function PollDetails({ id }: { id: string }) {
  const { me, can: holds } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{
    name: "edit" | "open" | "extend" | "withdraw";
    poll: Poll;
  }>();
  const [names, setNames] = useState(false);
  const params = { path: { pollId: id } };
  const query = useQuery({
    queryKey: ["poll", id],
    queryFn: async () => (await call(api.GET("/polls/{pollId}", { params }))).data,
    // The result follows within moments.
    refetchInterval: (of) => (of.state.data?.status === "counting" ? 5_000 : false),
  });
  return (
    <Loaded query={query}>
      {(poll) => {
        const can = (what: Poll["can"][number]) => !me.context.read_only && poll.can.includes(what);
        return (
          <>
            <PageHeader
              title={poll.title}
              intro={
                poll.status === "open"
                  ? t("You can answer until the end of {day}.", { day: formatDay(poll.last_day) })
                  : statusWords[poll.status]
              }
              action={
                <div className="flex flex-wrap gap-3">
                  {can("withdraw") && (
                    <Button onClick={() => show({ name: "withdraw", poll })}>
                      {poll.status === "draft" ? t("Discard") : t("Stop the poll")}
                    </Button>
                  )}
                  {can("extend") && (
                    <Button onClick={() => show({ name: "extend", poll })}>
                      {t("Give more time")}
                    </Button>
                  )}
                  {can("edit") && (
                    <Button onClick={() => show({ name: "edit", poll })}>{t("Edit")}</Button>
                  )}
                  {can("open") && (
                    <Button variant="primary" onClick={() => show({ name: "open", poll })}>
                      {t("Open the poll")}
                    </Button>
                  )}
                </div>
              }
            />
            <Done message={done} />
            <div className="space-y-6">
              {poll.withdrawn_reason && (
                <Notice tone="warning">
                  {t("This poll was stopped: {reason}", { reason: poll.withdrawn_reason })}
                </Notice>
              )}
              {poll.status === "counting" && (
                <Notice>{t("The answers are being counted. Look again in a minute.")}</Notice>
              )}
              <About poll={poll} />
              {poll.status === "draft" && <Preview poll={poll} />}
              {poll.status === "open" && <YourAnswers poll={poll} onDone={finish} />}
              {poll.status === "closed" && (
                <Section title={t("Result")}>
                  <div className="space-y-4">
                    {poll.could_answer !== null && (
                      <p>
                        {t("{answered} of {all} who could.", {
                          answered: answersWords(poll),
                          all: poll.could_answer,
                        })}
                      </p>
                    )}
                    {poll.too_few ? (
                      <Notice>
                        {t(
                          "Fewer than five answered this secret poll. The result is shown to nobody, because one could guess who chose what.",
                        )}
                      </Notice>
                    ) : (
                      poll.questions.map((question) => (
                        <QuestionResult key={question.id} question={question} />
                      ))
                    )}
                  </div>
                </Section>
              )}
              {poll.can.includes("see_names") &&
                (names ? (
                  <Names poll={poll} />
                ) : (
                  <Button onClick={() => setNames(true)}>{t("Show who chose what")}</Button>
                ))}
            </div>
            {open?.name === "edit" && (
              <RulesFirst office={!poll.group_id || holds("society.poll.manage")} onClose={close}>
                <PollForm
                  poll={open.poll}
                  onClose={close}
                  onDone={() => finish(t("Changes saved."))}
                />
              </RulesFirst>
            )}
            {open?.name === "open" && (
              <ActionDialog
                title={t("Open this poll?")}
                confirm={t("Open the poll")}
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/polls/{pollId}/open", { params }));
                  await finish(t("The poll is open."));
                }}
              >
                <p>{askedWords(open.poll)}</p>
                <p>
                  {t(
                    "They hear of it at once. The questions, who may answer and whether it is secret cannot change afterwards.",
                  )}
                </p>
              </ActionDialog>
            )}
            {open?.name === "extend" && (
              <FormDialog
                title={t("Give more time")}
                schema={extension}
                defaults={{ last_day: open.poll.last_day }}
                save={t("Save")}
                onClose={close}
                onSave={async (body) => {
                  await call(api.POST("/polls/{pollId}/extend", { params, body }));
                  await finish(t("There is more time now, and people hear of it."));
                }}
              >
                {(form) => (
                  <Input
                    form={form}
                    name="last_day"
                    type="date"
                    min={open.poll.last_day}
                    label={t("New last day")}
                  />
                )}
              </FormDialog>
            )}
            {open?.name === "withdraw" && (
              <ReasonDialog
                title={
                  open.poll.status === "draft" ? t("Discard this draft?") : t("Stop this poll?")
                }
                confirm={open.poll.status === "draft" ? t("Discard") : t("Stop the poll")}
                onClose={close}
                onSave={async (reason) => {
                  await call(api.POST("/polls/{pollId}/withdraw", { params, body: { reason } }));
                  await finish(t("The poll was stopped."));
                }}
              >
                {open.poll.status !== "draft" && (
                  <p>
                    {t(
                      "There will be no result, and it cannot be opened again. Everyone who could answer sees your reason.",
                    )}
                  </p>
                )}
              </ReasonDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}

function About({ poll }: { poll: Poll }) {
  return (
    <Panel className="space-y-3 p-4 sm:p-6">
      {poll.description && <Prose>{poll.description}</Prose>}
      <ul className="max-w-prose list-disc space-y-1 pl-5">
        {poll.group_id && (
          <li>
            {t("For the group")}{" "}
            <Link href={`/groups/${poll.group_id}`} className="link">
              {poll.group_name}
            </Link>
          </li>
        )}
        <li>{askedWords(poll)}</li>
        <li>
          {poll.secret
            ? t("It is secret. Nobody can see who chose what, not even the office.")
            : poll.group_id
              ? t(
                  "It is not secret. After the end, the office and those who look after the group can see who chose what.",
                )
              : t("It is not secret. After the end, the office can see who chose what.")}
        </li>
        <li>{t("Everyone who can answer sees the result after the end.")}</li>
        <li>{t("It shows opinions. It is not a legal vote and does not bind the society.")}</li>
      </ul>
      {(poll.status === "open" || poll.status === "draft") && (
        <p className="text-sm text-muted-foreground">
          {t("Written by {name}.", { name: poll.created_by })}{" "}
          {poll.status === "open" && `${answersWords(poll)}.`}
        </p>
      )}
    </Panel>
  );
}

function Preview({ poll }: { poll: Poll }) {
  return (
    <Section title={t("Questions")}>
      <Panel>
        <ol className="divide-y divide-border">
          {poll.questions.map((question) => (
            <li key={question.id} className="px-4 py-3">
              <p className="font-medium break-words">{question.wording}</p>
              <p className="text-sm text-muted-foreground">
                {kindWords[question.kind]}
                {!question.required && ` ${t("(optional)")}`}
              </p>
              {question.options.length > 0 && (
                <ul className="list-disc pl-5">
                  {question.options.map((option) => (
                    <li key={option.id}>{option.wording}</li>
                  ))}
                </ul>
              )}
            </li>
          ))}
        </ol>
      </Panel>
    </Section>
  );
}

const keyOf = (yours: PollYours) => yours.unit_id ?? "me";

/** The reader answers for each of their homes, or for themselves, and can change it until the end. */
function YourAnswers({ poll, onDone }: { poll: Poll; onDone: (message: string) => unknown }) {
  const { me, can } = useCurrent();
  // A form stays until it is sent, also when somebody else of the home answers meanwhile.
  const [forms, setForms] = useState(() =>
    poll.yours.filter((yours) => !yours.answered).map(keyOf),
  );
  const leave = (key: string) => setForms((all) => all.filter((other) => other !== key));
  if (poll.yours.length === 0 || !can("society.poll.answer")) return null;
  return poll.yours.map((yours) => {
    const key = keyOf(yours);
    const filling = yours.may_answer && (!yours.answered || forms.includes(key));
    return (
      <Section
        key={key}
        title={
          yours.unit_code
            ? t("Your answer for {unit}", { unit: yours.unit_code })
            : t("Your answer")
        }
      >
        <Panel>
          {me.context.read_only || !filling ? (
            <div className="space-y-3 p-4 sm:p-6">
              <Badge attention={!yours.answered}>
                {yours.answered ? t("Answered") : t("Your answer is missing")}
              </Badge>
              {yours.answered_by && (
                <p>{t("{name} answered for this home.", { name: yours.answered_by })}</p>
              )}
              {yours.answered && poll.secret && (
                <p>{t("Because the poll is secret, this screen does not show what was chosen.")}</p>
              )}
              <Chosen poll={poll} yours={yours} />
              {!me.context.read_only && yours.may_answer && (
                <Button onClick={() => setForms((all) => [...all, key])}>
                  {t("Change the answer")}
                </Button>
              )}
            </div>
          ) : (
            <AnswerForm
              poll={poll}
              yours={yours}
              onDone={async () => {
                await onDone(t("Your answer was saved. You can change it until the end."));
                leave(key);
                window.scrollTo({ top: 0 });
              }}
              onCancel={yours.answered ? () => leave(key) : undefined}
            />
          )}
        </Panel>
      </Section>
    );
  });
}

function Chosen({ poll, yours }: { poll: Poll; yours: PollYours }) {
  if (!yours.answers) return null;
  return (
    <dl className="space-y-2">
      {yours.answers.map((given) => {
        const question = poll.questions.find((q) => q.id === given.question_id);
        return (
          <div key={given.question_id}>
            <dt className="text-sm text-muted-foreground">{question?.wording}</dt>
            <dd className="font-medium break-words whitespace-pre-line">
              {given.words ??
                (given.rating
                  ? t("{stars} of 5 stars", { stars: given.rating })
                  : question?.options
                      .filter((option) => given.option_ids.includes(option.id))
                      .map((option) => option.wording)
                      .join(", "))}
            </dd>
          </div>
        );
      })}
    </dl>
  );
}
