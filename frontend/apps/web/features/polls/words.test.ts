import { describe, expect, it } from "vitest";

import { average, blankQuestion, linesOf, percent, questionProblem } from "./words";

describe("the result of a poll", () => {
  it("rounds shares and copes with no answers", () => {
    expect([percent(1, 3), percent(2, 3), percent(0, 0)]).toEqual([33, 67, 0]);
    expect([average([1, 0, 0, 0, 1]), average([0, 0, 0, 0, 0])]).toEqual(["3.0", null]);
  });
});

describe("a question as it is typed", () => {
  const asked = { ...blankQuestion, wording: "Which colour?" };
  it("needs words and at least two different answers", () => {
    expect(questionProblem(blankQuestion)).toBe("Write the question.");
    expect(questionProblem({ ...asked, options: "Blue\n \n" })).toMatch(/at least two/);
    expect(questionProblem({ ...asked, options: "Blue\nblue " })).toMatch(/twice/);
    expect(questionProblem({ ...asked, options: "Blue\nGreen" })).toBeUndefined();
    expect(questionProblem({ ...asked, kind: "rating" })).toBeUndefined();
    expect(linesOf(" Blue \n\nGreen")).toEqual(["Blue", "Green"]);
  });
  it("limits how many can be chosen", () => {
    const several = { ...asked, kind: "several" as const, options: "A\nB\nC" };
    expect(questionProblem({ ...several, most: "4" })).toMatch(/number from 2/);
    expect(questionProblem({ ...several, most: "2" })).toBeUndefined();
  });
});
