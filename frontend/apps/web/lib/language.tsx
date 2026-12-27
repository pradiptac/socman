import { Fragment, type ReactNode } from "react";

/**
 * The language of the screens. The English words are the keys of the dictionaries in `words/`, so the code
 * reads as before and a text without a translation shows in English. See ADR-0042.
 */
export const languages = {
  en: "English",
  hi: "हिन्दी",
  kn: "ಕನ್ನಡ",
  mr: "मराठी",
} as const;
export type Language = keyof typeof languages;

export const isLanguage = (value: unknown): value is Language =>
  typeof value === "string" && Object.hasOwn(languages, value);

type Words = Record<string, string>;
type Values = Record<string, string | number | false | null | undefined>;

/** Their names change with their content, like those of scripts, so a browser keeps them for good. */
const files: Record<Exclude<Language, "en">, () => URL> = {
  hi: () => new URL("../words/hi.json", import.meta.url),
  kn: () => new URL("../words/kn.json", import.meta.url),
  mr: () => new URL("../words/mr.json", import.meta.url),
};

/** Where the words of the reader are, or null for English, which is in the code. */
export const wordsFile = () => (current === "en" ? null : files[current]().href);

// Only ever set in the browser, where one person reads. The server prepares pages for many at once.
let words: Words = {};
let current: Language = "en";

export const language = () => current;

/** Before the first screen shows. Changing the language later loads the page again. */
export async function speak(wanted: Language) {
  if (wanted === "en") return;
  const answer = await fetch(files[wanted]());
  if (!answer.ok) throw new Error("The words could not be loaded.");
  words = (await answer.json()) as Words;
  current = wanted;
}

export const cookieName = "language";

/** Remembers the language on this device, for the sign-in, and loads the page again in it. */
export function changeTo(wanted: Language) {
  document.cookie = `${cookieName}=${wanted}; path=/; max-age=31536000; samesite=lax${location.protocol === "https:" ? "; secure" : ""}`;
  location.reload();
}

/** Puts the values where the text names them. */
export const fill = (pattern: string, values: Values) =>
  pattern.replace(/\{(\w+)\}/g, (whole, name: string) =>
    name in values ? String(values[name] || values[name] === 0 ? values[name] : "") : whole,
  );

/**
 * The text in the language of the reader. Values go in by name, since their place differs between languages:
 * `t("{name} is invited.", { name })`. Call it while showing, never while a file loads: use `get` or `say`.
 */
export const t = (text: string, values: Values = {}) => fill(words[text] ?? text, values);

/** count(2, "day", "days") is "2 days". */
export const count = (n: number, one: string, many: string) => `${n} ${t(n === 1 ? one : many)}`;

/** The message of a rule in a form that is written down outside of a screen. */
export const say = (text: string, values?: Values): Rule => ({ error: () => t(text, values) });
export type Rule = { error: () => string };

/** Spreading such lists would read their words while the file loads. */
export const joined = <A, B, C>(a: A, b: B, c: C): A & B & C =>
  Object.defineProperties(
    {},
    {
      ...Object.getOwnPropertyDescriptors(a),
      ...Object.getOwnPropertyDescriptors(b),
      ...Object.getOwnPropertyDescriptors(c),
    },
  ) as A & B & C;

/** A sentence with elements in it: `tx("Open <1>the bill</1>.", {}, { 1: (c) => <Link …>{c}</Link> })`. */
export function tx(
  text: string,
  values: Record<string, ReactNode>,
  parts: Record<string, (inner: ReactNode) => ReactNode> = {},
): ReactNode {
  const read = (piece: string): ReactNode =>
    piece
      .split(/(<\d+>.*?<\/\d+>|\{\w+\})/)
      .filter(Boolean)
      .map((bit, i) => {
        const part = /^<(\d+)>(.*)<\/\d+>$/.exec(bit);
        const name = /^\{(\w+)\}$/.exec(bit)?.[1];
        const shown = part ? parts[part[1]!]?.(read(part[2]!)) : name ? values[name] : bit;
        return <Fragment key={i}>{shown}</Fragment>;
      });
  return read(words[text] ?? text);
}

// Latin digits everywhere, as on bills, plates and doors.
const places: Record<Language, string | undefined> = {
  en: undefined, // As the browser is set up.
  hi: "hi-IN-u-nu-latn",
  kn: "kn-IN-u-nu-latn",
  mr: "mr-IN-u-nu-latn",
};

/** Like Intl.DateTimeFormat in the language of the reader, which is not known yet when a file loads. */
export function dates(options: Intl.DateTimeFormatOptions) {
  let format: Intl.DateTimeFormat | undefined;
  return {
    format: (at: Date | number) =>
      (format ??= new Intl.DateTimeFormat(places[current], options)).format(at),
  };
}

/** "today", "tomorrow" or "in 8 days". */
export const inDays = (days: number) =>
  new Intl.RelativeTimeFormat(places[current], { numeric: "auto" }).format(days, "day");

export function numbers(options: Intl.NumberFormatOptions) {
  let format: Intl.NumberFormat | undefined;
  return {
    format: (value: number) =>
      (format ??= new Intl.NumberFormat(places[current], options)).format(value),
  };
}
