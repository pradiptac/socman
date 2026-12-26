import { describe, expect, it } from "vitest";

import { openingOf, outcomeOf, stateOf } from "./words";

describe("words about devices", () => {
  it("says what is wrong, and silence comes first", () => {
    expect(stateOf({ status: "working", fault: null })).toEqual({
      words: "Working",
      attention: false,
    });
    expect(stateOf({ status: "faulty", fault: "jammed" }).words).toBe("Jammed");
    expect(stateOf({ status: "silent", fault: "jammed" }).words).toBe("Does not answer");
  });

  it("tells the guard why somebody was sent to them", () => {
    const why = (kind: "code" | "card", reason: string) =>
      outcomeOf({ kind, outcome: "ask_guard", reason });
    expect(why("code", "used")).toBe("Sent to the guard. The pass had been used.");
    expect(why("card", "blocked")).toBe("Sent to the guard. The card is blocked.");
    expect(why("code", "blocked")).toContain("not to be let in");
    expect(why("code", "something new")).toBe("Sent to the guard. Somebody has to check.");
  });

  it("names the staff number that nobody has", () => {
    expect(
      outcomeOf({ kind: "attendance", outcome: "refused", reason: "unknown", note: "99" }),
    ).toBe("Nobody has the staff number 99");
  });

  it("never says that a barrier opened when it did not", () => {
    expect(openingOf({ status: "failed", reason: "jammed" })).toBe(
      "It did not open. It is jammed.",
    );
    expect(openingOf({ status: "failed", reason: "other" })).toBe("It did not open.");
    expect(openingOf({ status: "no_answer", reason: null })).toBe("The barrier did not answer.");
  });
});
