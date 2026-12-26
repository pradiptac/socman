"use client";

import { useMutation } from "@tanstack/react-query";
import { Star } from "lucide-react";
import { useId, useState } from "react";

import { Button, FormError } from "@/components/ui";
import {
  api,
  call,
  errorMessage,
  type Poll,
  type PollGiven,
  type PollQuestion,
  type PollYours,
} from "@/lib/api/client";
import { t } from "@/lib/language";

const nothing = (id: string): PollGiven => ({
  question_id: id,
  option_ids: [],
  rating: null,
  words: null,
});

const isEmpty = (answer: PollGiven) =>
  answer.option_ids.length === 0 && !answer.rating && !answer.words?.trim();

/** Takes the answers of a home or of the reader. What was chosen before is there, unless the poll is secret. */
export function AnswerForm({
  poll,
  yours,
  onDone,
  onCancel,
}: {
  poll: Poll;
  yours: PollYours;
  onDone: () => unknown;
  onCancel?: () => void;
}) {
  const [answers, setAnswers] = useState<PollGiven[]>(
    poll.questions.map(
      ({ id }) => yours.answers?.find((given) => given.question_id === id) ?? nothing(id),
    ),
  );
  const [checked, setChecked] = useState(false);
  const missing = (i: number) => poll.questions[i]!.required && isEmpty(answers[i]!);
  const mutation = useMutation({
    mutationFn: () =>
      call(
        api.PUT("/polls/{pollId}/answer", {
          params: { path: { pollId: poll.id } },
          body: { unit_id: yours.unit_id, answers: answers.filter((given) => !isEmpty(given)) },
        }),
      ),
    onSuccess: onDone,
  });
  return (
    <form
      className="space-y-6 p-4 sm:p-6"
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        setChecked(true);
        const first = poll.questions.findIndex((_, i) => missing(i));
        if (first >= 0) {
          event.currentTarget.querySelectorAll("fieldset")[first]?.querySelector("input")?.focus();
          event.currentTarget
            .querySelectorAll("fieldset")
            [first]?.querySelector("textarea")
            ?.focus();
          return;
        }
        if (!mutation.isPending) mutation.mutate();
      }}
    >
      {poll.questions.map((question, i) => (
        <QuestionField
          key={question.id}
          question={question}
          given={answers[i]!}
          problem={checked && missing(i) ? t("Please answer this question.") : undefined}
          onChange={(next) =>
            setAnswers(answers.map((given, at) => (at === i ? { ...given, ...next } : given)))
          }
        />
      ))}
      <FormError message={mutation.error ? errorMessage(mutation.error) : undefined} />
      <div className="flex flex-wrap gap-3">
        <Button type="submit" variant="primary" busy={mutation.isPending}>
          {yours.answered ? t("Save the new answer") : t("Send answer")}
        </Button>
        {onCancel && <Button onClick={onCancel}>{t("Cancel")}</Button>}
      </div>
    </form>
  );
}

function QuestionField({
  question,
  given,
  problem,
  onChange,
}: {
  question: PollQuestion;
  given: PollGiven;
  problem?: string;
  onChange: (next: Partial<PollGiven>) => void;
}) {
  const id = useId();
  const { kind, max_choices } = question;
  const chosen = given.option_ids;
  const several = kind === "several";
  const hint =
    several && max_choices && max_choices < question.options.length
      ? t("Choose up to {n}.", { n: max_choices })
      : several
        ? t("You can choose more than one.")
        : kind === "rating"
          ? t("One star is the worst, five are the best.")
          : "";
  const about = [hint && `${id}-hint`, problem && `${id}-problem`].filter(Boolean).join(" ");
  return (
    <fieldset aria-describedby={about || undefined} className="space-y-2">
      <legend className="text-lg font-semibold break-words">
        {question.wording}
        {!question.required && (
          <span className="text-base font-normal text-muted-foreground"> {t("(optional)")}</span>
        )}
      </legend>
      {hint && (
        <p id={`${id}-hint`} className="text-sm text-muted-foreground">
          {hint}
        </p>
      )}
      {(kind === "one" || several) &&
        question.options.map((option) => {
          const on = chosen.includes(option.id);
          return (
            <label
              key={option.id}
              className="flex min-h-12 items-center gap-3 rounded-lg border border-border px-4 py-2 has-checked:border-primary has-checked:bg-primary-soft"
            >
              <input
                type={several ? "checkbox" : "radio"}
                name={id}
                className="size-5 shrink-0 accent-primary"
                checked={on}
                disabled={several && !on && !!max_choices && chosen.length >= max_choices}
                onChange={() =>
                  onChange({
                    option_ids: !several
                      ? [option.id]
                      : on
                        ? chosen.filter((other) => other !== option.id)
                        : [...chosen, option.id],
                  })
                }
              />
              <span className="min-w-0 break-words">{option.wording}</span>
            </label>
          );
        })}
      {kind === "rating" && (
        <div className="flex gap-1">
          {[1, 2, 3, 4, 5].map((stars) => (
            <label
              key={stars}
              className="grid size-12 cursor-pointer place-items-center rounded-lg has-focus-visible:outline-2 has-focus-visible:outline-primary"
            >
              <input
                type="radio"
                name={id}
                className="sr-only"
                aria-label={t("{stars} of 5 stars", { stars })}
                checked={given.rating === stars}
                onChange={() => onChange({ rating: stars })}
              />
              <Star
                aria-hidden
                className={
                  stars <= (given.rating ?? 0)
                    ? "size-8 fill-primary text-primary"
                    : "size-8 text-muted-foreground"
                }
              />
            </label>
          ))}
        </div>
      )}
      {!question.required && kind !== "text" && !several && !isEmpty(given) && (
        <Button variant="quiet" onClick={() => onChange(nothing(question.id))}>
          {t("Take this answer back")}
        </Button>
      )}
      {kind === "text" && (
        <textarea
          aria-label={question.wording}
          rows={3}
          maxLength={2000}
          className="control"
          value={given.words ?? ""}
          onChange={(event) => onChange({ words: event.target.value })}
        />
      )}
      {problem && (
        <p id={`${id}-problem`} role="alert" className="text-sm font-medium text-destructive">
          {problem}
        </p>
      )}
    </fieldset>
  );
}
