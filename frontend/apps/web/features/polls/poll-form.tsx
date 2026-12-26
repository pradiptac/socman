"use client";

import { useState } from "react";
import { z } from "zod";

import { FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Button, Field } from "@/components/ui";
import { api, ApiError, call, type Poll } from "@/lib/api/client";
import { day, optionalText, text, useIdempotencyKey } from "@/lib/forms";
import { today } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

import {
  blankQuestion,
  kindWords,
  linesOf,
  questionProblem,
  typedQuestions,
  type Asked,
} from "./words";

const form = z.object({
  title: text(200),
  description: optionalText(5000),
  voters: z.enum(["owners", "residents", "members"]),
  counts: z.enum(["home", "person"]),
  secret: z.enum(["no", "yes"]),
  last_day: day,
});

/** A day as a date field holds it, some days from now. */
const daysAhead = (n: number) =>
  new Date(Date.parse(today()) + n * 86_400_000).toISOString().slice(0, 10);

/** Writes a poll, or changes a draft. */
export function PollForm({
  poll,
  groupId,
  onClose,
  onDone,
}: {
  poll?: Poll;
  groupId?: string;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const { societyId } = useCurrent();
  const keyOf = useIdempotencyKey();
  const group = poll ? poll.group_id : (groupId ?? null);
  const [questions, setQuestions] = useState<Asked[]>(
    poll ? typedQuestions(poll) : [blankQuestion],
  );
  const [checked, setChecked] = useState(false);
  const change = (at: number, next: Partial<Asked>) =>
    setQuestions(questions.map((q, i) => (i === at ? { ...q, ...next } : q)));
  return (
    <FormDialog
      title={poll ? t("Edit poll") : t("Write a poll")}
      schema={form}
      defaults={{
        title: poll?.title ?? "",
        description: poll?.description ?? "",
        voters: group ? "members" : (poll?.voters ?? "residents"),
        counts: poll?.counts ?? (group ? "person" : "home"),
        secret: poll?.secret ? "yes" : "no",
        last_day: poll?.last_day ?? daysAhead(7),
      }}
      save={poll ? t("Save changes") : t("Save draft")}
      onClose={onClose}
      onSave={async (values) => {
        setChecked(true);
        if (questions.some(questionProblem)) {
          throw new ApiError(0, "QUESTIONS", t("One of the questions is not complete."));
        }
        const body = {
          ...values,
          group_id: group,
          secret: values.secret === "yes",
          questions: questions.map(({ kind, wording, required, most, options }) => ({
            kind,
            wording,
            required,
            max_choices: kind === "several" && most.trim() ? Number(most) : null,
            options: kind === "one" || kind === "several" ? linesOf(options) : [],
          })),
        };
        if (poll) {
          await call(
            api.PATCH("/polls/{pollId}", {
              params: { path: { pollId: poll.id } },
              body: { ...body, version: poll.version },
            }),
          );
          return onDone(poll.id);
        }
        const { data } = await call(
          api.POST("/societies/{societyId}/polls", {
            params: { path: { societyId }, header: { "Idempotency-Key": keyOf(body) } },
            body,
          }),
        );
        return onDone(data.id);
      }}
    >
      {(fields) => (
        <>
          <Input form={fields} name="title" label={t("What it is about")} />
          <TextArea
            form={fields}
            name="description"
            label={t("What people should know first (optional)")}
            rows={3}
          />
          {!group && (
            <Select
              form={fields}
              name="voters"
              label={t("Who may answer")}
              hint={t("In a home that is let, the owner or the people who live there.")}
              options={[
                ["residents", t("The people who live here, for daily matters")],
                ["owners", t("The owners, for matters of the society")],
              ]}
            />
          )}
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Select
              form={fields}
              name="counts"
              label={t("How answers count")}
              options={[
                ["home", t("One answer for each home")],
                ["person", t("One answer for each person")],
              ]}
            />
            <Input
              form={fields}
              name="last_day"
              type="date"
              min={today()}
              max={daysAhead(92)}
              label={t("Last day to answer")}
            />
          </div>
          <Select
            form={fields}
            name="secret"
            label={t("Is it secret?")}
            hint={t("This cannot change once the poll is open.")}
            options={[
              ["no", t("No, the office can see who chose what after the end")],
              ["yes", t("Yes, nobody can see who chose what")],
            ]}
          />
          {questions.map((question, i) => (
            <Question
              key={i}
              number={i + 1}
              question={question}
              problem={checked ? questionProblem(question) : undefined}
              onChange={(next) => change(i, next)}
              onRemove={
                questions.length > 1
                  ? () => setQuestions(questions.filter((_, at) => at !== i))
                  : undefined
              }
            />
          ))}
          {questions.length < 30 && (
            <Button onClick={() => setQuestions([...questions, blankQuestion])}>
              {t("Add a question")}
            </Button>
          )}
        </>
      )}
    </FormDialog>
  );
}

function Question({
  number,
  question,
  problem,
  onChange,
  onRemove,
}: {
  number: number;
  question: Asked;
  problem?: string;
  onChange: (next: Partial<Asked>) => void;
  onRemove?: () => void;
}) {
  const choose = question.kind === "one" || question.kind === "several";
  return (
    <fieldset className="space-y-3 rounded-lg border border-border p-4">
      <legend className="px-1 font-semibold">{t("Question {number}", { number })}</legend>
      <Field label={t("Question")} error={problem}>
        {(props) => (
          <input
            {...props}
            maxLength={500}
            autoComplete="off"
            value={question.wording}
            onChange={(event) => onChange({ wording: event.target.value })}
          />
        )}
      </Field>
      <Field label={t("How to answer it")}>
        {(props) => (
          <select
            {...props}
            value={question.kind}
            onChange={(event) => onChange({ kind: event.target.value as Asked["kind"] })}
          >
            {Object.entries(kindWords).map(([kind, words]) => (
              <option key={kind} value={kind}>
                {words}
              </option>
            ))}
          </select>
        )}
      </Field>
      {choose && (
        <Field label={t("Answers to choose from")} hint={t("Each on its own line.")}>
          {(props) => (
            <textarea
              {...props}
              rows={4}
              value={question.options}
              onChange={(event) => onChange({ options: event.target.value })}
            />
          )}
        </Field>
      )}
      {question.kind === "several" && (
        <Field label={t("How many can be chosen, at most (optional)")}>
          {(props) => (
            <input
              {...props}
              inputMode="numeric"
              autoComplete="off"
              value={question.most}
              onChange={(event) => onChange({ most: event.target.value })}
            />
          )}
        </Field>
      )}
      <div className="flex flex-wrap items-center justify-between gap-x-6">
        <label className="flex min-h-11 items-center gap-3">
          <input
            type="checkbox"
            className="size-5 accent-primary"
            checked={question.required}
            onChange={(event) => onChange({ required: event.target.checked })}
          />
          {t("Has to be answered")}
        </label>
        {onRemove && (
          <Button variant="quiet" onClick={onRemove}>
            {t("Remove question {number}", { number })}
          </Button>
        )}
      </div>
    </fieldset>
  );
}
