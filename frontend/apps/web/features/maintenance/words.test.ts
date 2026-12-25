import { describe, expect, it } from "vitest";

import type { TicketUpdate } from "@/lib/api/client";

import { count, daysUntil, duration, happened, howOften, linesOf, timing } from "./words";

const update = (kind: TicketUpdate["kind"], rest: Partial<TicketUpdate> = {}): TicketUpdate => ({
  id: "u",
  kind,
  actor_name: "Asha",
  text: null,
  assignee_name: null,
  value: null,
  created_at: "2026-07-01T10:00:00Z",
  ...rest,
});

describe("happened", () => {
  it.each([
    [update("assigned", { assignee_name: "Tarun" }), "gave it to Tarun"],
    [update("moved", { value: "Lifts" }), "moved it to “Lifts”"],
    [update("priority", { value: "urgent" }), "changed it to “Urgent”"],
    [update("closed"), "confirmed that it is solved"],
    [update("closed", { actor_name: null }), "Closed without an answer"],
  ])("%#", (entry, words) => {
    expect(happened(entry)).toBe(words);
  });
});

describe("timing", () => {
  const ticket = {
    status: "open" as const,
    reply_due_at: "2026-07-01T10:00:00Z",
    replied_at: null,
    resolve_due_at: "2026-07-03T10:00:00Z",
    done_at: null,
    ended_at: null,
  };
  it("names the first reply until someone gave it", () => {
    expect(timing(ticket)).toMatch(/^First reply by /);
    expect(timing({ ...ticket, replied_at: "2026-07-01T09:00:00Z" })).toMatch(/^To be solved by /);
    expect(timing({ ...ticket, reply_due_at: null })).toMatch(/^To be solved by /);
  });
  it("says how it ended", () => {
    expect(timing({ ...ticket, status: "done", done_at: "2026-07-02T10:00:00Z" })).toMatch(
      /^Done /,
    );
    expect(timing({ ...ticket, status: "closed", ended_at: "2026-07-02T10:00:00Z" })).toMatch(
      /^Closed /,
    );
  });
});

it("says how often", () => {
  expect(howOften({ every: 1, unit: "month" })).toBe("Every month");
  expect(howOften({ every: 3, unit: "week" })).toBe("Every 3 weeks");
});

it.each([
  [0, "0 min"],
  [45, "45 min"],
  [120, "2 h"],
  [95, "1 h 35 min"],
])("shows %i minutes as %s", (minutes, words) => {
  expect(duration(minutes)).toBe(words);
});

it("counts without the noise of floating point", () => {
  expect(count(0.1 + 0.2, "metres")).toBe("0.3 metres");
});

it("reads one step from each line", () => {
  expect(linesOf(" Check the seals \n\n Grease\n")).toEqual(["Check the seals", "Grease"]);
});

it("counts days across a change of the clock", () => {
  expect(daysUntil("2026-04-01", "2026-03-28")).toBe(4);
  expect(daysUntil("2026-03-27", "2026-03-28")).toBe(-1);
});
