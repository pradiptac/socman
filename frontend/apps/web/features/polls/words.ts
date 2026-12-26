import type { Poll, PollListItem, PollQuestion } from "@/lib/api/client";
import { formatDay } from "@/lib/format";
import { count, t } from "@/lib/language";

export const statusWords: Record<PollListItem["status"], string> = {
  get draft() {
    return t("Draft");
  },
  get open() {
    return t("Open for answers");
  },
  get counting() {
    return t("Being counted");
  },
  get closed() {
    return t("Ended");
  },
  get withdrawn() {
    return t("Stopped");
  },
};

export const kindWords: Record<PollQuestion["kind"], string> = {
  get one() {
    return t("Choose one answer");
  },
  get several() {
    return t("Choose several answers");
  },
  get rating() {
    return t("One to five stars");
  },
  get text() {
    return t("Write something");
  },
};

/** Who may answer, and how often. */
export function askedWords({ voters, counts }: Pick<PollListItem, "voters" | "counts">): string {
  const who = {
    owners: t("The owners"),
    residents: t("The people who live here"),
    members: t("The people of the group"),
  }[voters];
  return counts === "home"
    ? t("{who} answer, once for each home.", { who })
    : t("{who} answer, each for themselves.", { who });
}

export function whenWords(poll: Pick<PollListItem, "status" | "last_day">): string {
  const day = formatDay(poll.last_day);
  switch (poll.status) {
    case "open":
      return t("until {day}", { day });
    case "closed":
    case "counting":
      return t("ended on {day}", { day });
    default:
      return "";
  }
}

export const answersWords = (poll: Pick<PollListItem, "answered" | "counts">) =>
  poll.counts === "home"
    ? count(poll.answered, "home has answered", "homes have answered")
    : count(poll.answered, "person has answered", "people have answered");

/** A share as a whole percentage. Nothing chosen by nobody. */
export const percent = (votes: number, all: number) =>
  all === 0 ? 0 : Math.round((votes * 100) / all);

/** The middle of the stars given, with one digit. */
export function average(ratings: number[]): string | null {
  const votes = ratings.reduce((sum, n) => sum + n, 0);
  if (votes === 0) return null;
  return (ratings.reduce((sum, n, i) => sum + n * (i + 1), 0) / votes).toFixed(1);
}

/** Lines of a text field, without empty ones. */
export const linesOf = (typed: string) =>
  typed
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);

export type Asked = {
  kind: PollQuestion["kind"];
  wording: string;
  required: boolean;
  most: string;
  options: string;
};

export const blankQuestion: Asked = {
  kind: "one",
  wording: "",
  required: true,
  most: "",
  options: "",
};

/** The questions as someone typed them. */
export const typedQuestions = (poll: Poll): Asked[] =>
  poll.questions.map(({ kind, wording, required, max_choices, options }) => ({
    kind,
    wording,
    required,
    most: max_choices && max_choices < options.length ? String(max_choices) : "",
    options: options.map((option) => option.wording).join("\n"),
  }));

/** What is wrong with a question, in words for the person who writes it. */
export function questionProblem({ kind, wording, most, options }: Asked): string | undefined {
  if (!wording.trim()) return t("Write the question.");
  if (kind !== "one" && kind !== "several") return undefined;
  const lines = linesOf(options);
  if (lines.length < 2) return t("Give at least two answers, each on its own line.");
  if (lines.length > 20) return t("Give at most 20 answers.");
  if (new Set(lines.map((line) => line.toLowerCase())).size < lines.length)
    return t("One of the answers is there twice.");
  if (kind === "several" && most.trim()) {
    const n = Number(most);
    if (!Number.isInteger(n) || n < 2 || n > lines.length)
      return t("Enter a number from 2 to the number of answers.");
  }
  return undefined;
}
