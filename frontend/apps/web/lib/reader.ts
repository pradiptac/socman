import { cookies, headers } from "next/headers";
import type { Metadata } from "next";

import { cookieName, isLanguage, type Language } from "@/lib/language";

/** The language to begin a page in: the one last used on this device, or else what the browser asks for. */
export async function readerLanguage(): Promise<Language> {
  const kept = (await cookies()).get(cookieName)?.value;
  if (isLanguage(kept)) return kept;
  const asked = (await headers()).get("accept-language") ?? "";
  // Browsers list the languages in the order of preference.
  const first = asked.split(",").map((part) => part.trim().slice(0, 2).toLowerCase());
  return first.find(isLanguage) ?? "en";
}

const dictionaries: Record<Exclude<Language, "en">, () => Promise<{ default: object }>> = {
  hi: () => import("@/words/hi.json"),
  kn: () => import("@/words/kn.json"),
  mr: () => import("@/words/mr.json"),
};

/** The title of a page, in the language of the reader. */
export const titled = (title: string) => async (): Promise<Metadata> => {
  const language = await readerLanguage();
  if (language === "en") return { title };
  const words = (await dictionaries[language]()).default as Record<string, string>;
  return { title: words[title] ?? title };
};
