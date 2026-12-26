import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

import hi from "./hi.json";
import kn from "./kn.json";
import mr from "./mr.json";
import { texts } from "./texts";

const shown = texts(fileURLToPath(new URL("..", import.meta.url)));
const marks = (text: string) => (text.match(/\{\w+\}|<\/?\d+>/g) ?? []).sort();

describe.each(Object.entries({ hi, kn, mr } as Record<string, Record<string, string>>))(
  "%s",
  (_, words) => {
    it("has every text of the screens, and no other", () => {
      expect([...shown].filter((text) => !words[text])).toEqual([]);
      expect(Object.keys(words).filter((text) => !shown.has(text))).toEqual([]);
    });
    it("keeps what is filled in", () => {
      const lost = Object.entries(words).filter(
        ([text, translated]) => marks(text).join() !== marks(translated).join(),
      );
      expect(lost).toEqual([]);
    });
  },
);
