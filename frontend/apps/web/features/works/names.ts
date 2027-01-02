import { z } from "zod";

import { t } from "@/lib/language";

/** What somebody typed, one name on each line, as a list. */
export const namesOf = (typed: string) =>
  typed
    .split(/[\n,;]/)
    .map((name) => name.trim().replace(/\s+/g, " "))
    .filter(Boolean);

/** A list of names in a text field. The guard could not tell two people with one name apart. */
export const nameList = (most: number) =>
  z.string().transform((typed, context) => {
    const names = namesOf(typed);
    const miss = (message: string) => context.addIssue({ code: "custom", message });
    const seen = new Set<string>();
    for (const name of names) {
      if (name.length > 80) miss(t("“{name}…” is too long.", { name: name.slice(0, 20) }));
      if (seen.has(name.toLowerCase()))
        miss(
          t("“{name}” is there twice. Add something by which the guard can tell them apart.", {
            name,
          }),
        );
      seen.add(name.toLowerCase());
    }
    if (names.length > most) miss(t("Write at most {most} names.", { most }));
    return names;
  });
