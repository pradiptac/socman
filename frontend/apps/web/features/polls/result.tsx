"use client";

import { useQuery } from "@tanstack/react-query";

import { Empty, Loaded, Panel, Section } from "@/components/ui";
import { api, call, type Poll, type PollQuestion } from "@/lib/api/client";
import { t } from "@/lib/language";

import { average, percent } from "./words";

/** One answer with a bar as long as its share. An SVG, as the security policy refuses styles in the page. */
function Bar({ label, votes, all }: { label: string; votes: number; all: number }) {
  const share = percent(votes, all);
  return (
    <li className="space-y-1">
      <p className="flex justify-between gap-4">
        <span className="min-w-0 break-words">{label}</span>
        <span className="shrink-0 font-medium tabular-nums">
          {votes} ({share}%)
        </span>
      </p>
      <svg aria-hidden width="100%" height="12" className="rounded-full bg-muted">
        <rect width={`${share}%`} height="12" className="fill-primary" />
      </svg>
    </li>
  );
}

export function QuestionResult({ question }: { question: PollQuestion }) {
  const { kind, wording, options, ratings, words } = question;
  const all = question.answered ?? 0;
  const middle = ratings && average(ratings);
  if (question.too_few) {
    return (
      <Panel className="space-y-3 p-4 sm:p-6">
        <h3 className="text-lg font-semibold break-words">{wording}</h3>
        <p>
          {t(
            "Fewer than five answered this question. The result is shown to nobody, because one could guess who chose what.",
          )}
        </p>
      </Panel>
    );
  }
  return (
    <Panel className="space-y-3 p-4 sm:p-6">
      <h3 className="text-lg font-semibold break-words">{wording}</h3>
      <p className="text-sm text-muted-foreground">
        {all === 1 ? t("1 answer") : t("{all} answers", { all })}
        {kind === "several" && `. ${t("Several could be chosen, so it can be more than 100%.")}`}
        {middle && `. ${t("On average {middle} of 5 stars", { middle })}`}
      </p>
      {kind === "text" ? (
        words ? (
          <ul className="max-h-96 space-y-2 overflow-y-auto" tabIndex={0} aria-label={wording}>
            {words.map((said, i) => (
              <li key={i} className="rounded-lg bg-muted px-4 py-2 break-words whitespace-pre-line">
                {said}
              </li>
            ))}
          </ul>
        ) : (
          <p>{t("Only whoever looks after the poll reads what people wrote.")}</p>
        )
      ) : (
        <ul className="space-y-3">
          {options.map((option) => (
            <Bar key={option.id} label={option.wording} votes={option.votes ?? 0} all={all} />
          ))}
          {ratings
            ?.map((votes, i) => (
              <Bar
                key={i}
                label={i === 0 ? t("1 star") : t("{n} stars", { n: i + 1 })}
                votes={votes}
                all={all}
              />
            ))
            .reverse()}
        </ul>
      )}
    </Panel>
  );
}

/** Who chose what, for those who look after a poll that was not secret. */
export function Names({ poll }: { poll: Poll }) {
  const query = useQuery({
    queryKey: ["poll-names", poll.id],
    queryFn: async () =>
      (await call(api.GET("/polls/{pollId}/answers", { params: { path: { pollId: poll.id } } })))
        .data.items,
  });
  return (
    <Section title={t("Who chose what")}>
      <Loaded query={query}>
        {(items) => (
          <Panel>
            {items.length === 0 && <Empty>{t("Nobody has answered.")}</Empty>}
            <ul className="divide-y divide-border">
              {items.map((item, i) => (
                <li key={i} className="px-4 py-3">
                  <p className="font-semibold">
                    {[item.unit_code, item.name].filter(Boolean).join(", ")}
                  </p>
                  <dl className="space-y-1">
                    {item.answers.map((answer) => (
                      <div key={answer.question_id}>
                        <dt className="text-sm text-muted-foreground">
                          {poll.questions.find((q) => q.id === answer.question_id)?.wording}
                        </dt>
                        <dd className="break-words whitespace-pre-line">{answer.text}</dd>
                      </div>
                    ))}
                  </dl>
                </li>
              ))}
            </ul>
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}
