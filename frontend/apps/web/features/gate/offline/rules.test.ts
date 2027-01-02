import { describe, expect, it } from "vitest";

import type { OfflineBundle, OfflineEvent, OfflinePass } from "@/lib/api/client";

import { bundleState, insideNow, judge, readCode } from "./rules";

const at = (time: string) => `2026-03-02T${time}:00Z`;
const pass = (id: string, more: Partial<OfflinePass> = {}): OfflinePass => ({
  credential_id: id,
  token_hash: `hash-${id}`,
  kind: "pass",
  name: `Visitor ${id}`,
  units: "A-101",
  host_names: "Rohan",
  purpose: "guest",
  party_size: 2,
  registration: null,
  people: null,
  single_use: true,
  open: [{ from: at("09:00"), until: at("17:00") }],
  ...more,
});
const bundle = {
  gate_name: "Main gate",
  issued_at: at("08:00"),
  expires_at: at("20:00"),
  passes: [pass("one"), pass("daily", { single_use: false })],
  inside: [
    {
      visit_id: "v1",
      token_hash: "hash-early",
      credential_id: "early",
      old_hashes: ["hash-early-yesterday"],
      name: "Early",
      units: "B-201",
      party_size: 1,
      entered_at: at("07:30"),
    },
  ],
} as unknown as OfflineBundle;
const entered = (id: string, credential: string): OfflineEvent => ({
  id,
  at: at("10:00"),
  kind: "entered",
  credential_id: credential,
  party_size: 2,
});
const noon = new Date(at("12:00"));

describe("judge", () => {
  it("knows a pass of the day", () => {
    expect(judge(bundle, [], "hash-one", noon)).toMatchObject({
      kind: "open",
      pass: { name: "Visitor one" },
    });
    expect(judge(bundle, [], "hash-other", noon)).toEqual({ kind: "refused", why: "unknown" });
  });

  it("lets somebody leave with the code of any day", () => {
    // The pass has one code for today and one for tomorrow.
    const two = {
      ...bundle,
      passes: [...bundle.passes, pass("daily", { token_hash: "hash-tomorrow" })],
    };
    const events = [entered("e1", "daily")];
    for (const hash of ["hash-daily", "hash-tomorrow"]) {
      expect(judge(two, events, hash, noon)).toMatchObject({
        kind: "inside",
        person: { key: "e1" },
      });
    }
    expect(judge(two, [], "hash-early-yesterday", noon)).toMatchObject({
      kind: "inside",
      person: { key: "v1" },
    });
  });

  it("keeps to the hours", () => {
    for (const time of ["08:59", "17:00"]) {
      const verdict = judge(bundle, [], "hash-one", new Date(at(time)));
      expect(verdict).toMatchObject({ kind: "refused", why: "closed" });
    }
  });

  it("sees who is inside, and accepts a pass for one visit once", () => {
    const events = [entered("e1", "one")];
    expect(judge(bundle, events, "hash-one", noon)).toMatchObject({
      kind: "inside",
      person: { who: { entry_event_id: "e1" }, name: "Visitor one" },
    });
    events.push({ id: "e2", at: at("11:00"), kind: "left", entry_event_id: "e1" });
    expect(judge(bundle, events, "hash-one", noon)).toMatchObject({ kind: "refused", why: "used" });
  });

  it("lets the people of a group in one after the other", () => {
    const people = ["Asha", "Binu", "Chitra"].map((name) => ({
      id: name,
      name,
      state: "expected" as const,
    }));
    const group = { ...bundle, passes: [pass("group", { people })] };
    const came = (id: string, ...names: string[]) => ({ ...entered(id, "group"), people: names });
    const went = (id: string, entry: string, ...names: string[]): OfflineEvent => ({
      id,
      at: at("11:00"),
      kind: "left",
      entry_event_id: entry,
      people: names,
    });
    expect(judge(group, [], "hash-group", noon)).toMatchObject({ kind: "open", pass: { people } });
    const events: OfflineEvent[] = [came("e1", "Asha")];
    expect(judge(group, events, "hash-group", noon)).toMatchObject({
      kind: "open",
      pass: { people: [{ name: "Binu" }, { name: "Chitra" }] },
    });
    events.push(came("e2", "Binu", "Chitra"));
    expect(judge(group, events, "hash-group", noon).kind).toBe("inside");
    events.push(went("e3", "e2", "Binu"));
    expect(insideNow(group, events)).toMatchObject([
      { people: [{ name: "Chitra" }], party_size: 1 },
      { people: [{ name: "Asha" }], party_size: 1 },
      { name: "Early" },
    ]);
    // Workers go to lunch and come back. Somebody of a pass for one visit does not.
    const workers = { ...bundle, passes: [pass("group", { people, single_use: false })] };
    expect(judge(workers, events, "hash-group", noon)).toMatchObject({
      kind: "open",
      pass: { people: [{ name: "Binu" }] },
    });
    const once = { ...bundle, passes: [pass("group", { people, single_use: true })] };
    expect(judge(once, events, "hash-group", noon).kind).toBe("inside");
    // Without names everybody leaves.
    events.push(went("e4", "e1", "Asha"), went("e5", "e2"));
    expect(insideNow(group, events)).toMatchObject([{ name: "Early" }]);
    expect(judge(once, events, "hash-group", noon)).toMatchObject({ kind: "refused", why: "used" });
    const nobody = { ...bundle, passes: [pass("group", { people: [] })] };
    expect(judge(nobody, [], "hash-group", noon)).toMatchObject({ kind: "refused", why: "nobody" });
  });

  it("accepts a pass for several visits again", () => {
    const events: OfflineEvent[] = [
      entered("e1", "daily"),
      { id: "e2", at: at("11:00"), kind: "left", entry_event_id: "e1" },
    ];
    expect(judge(bundle, events, "hash-daily", noon).kind).toBe("open");
  });
});

it("lists who is inside, from before and from now", () => {
  const events: OfflineEvent[] = [
    entered("e1", "one"),
    { id: "e2", at: at("10:30"), kind: "entered", visitor_name: "Ambulance", reason: "Fire" },
  ];
  expect(insideNow(bundle, events).map((person) => person.name)).toEqual([
    "Ambulance",
    "Visitor one",
    "Early",
  ]);
  events.push({ id: "e3", at: at("11:00"), kind: "left", visit_id: "v1" });
  expect(insideNow(bundle, events)).toHaveLength(2);
});

it("stops with the bundle, and when the clock was set back", () => {
  expect(bundleState(undefined, noon)).toBe("none");
  expect(bundleState(bundle, noon)).toBe("ready");
  expect(bundleState(bundle, new Date(at("20:00")))).toBe("over");
  expect(bundleState(bundle, new Date(at("07:00")))).toBe("wrong clock");
});

it("reads what someone types or scans", () => {
  const token = "abcdefghijklmnopqrstuvwxyz012345";
  expect(readCode(" 123 456 ")).toEqual({ code: "123456" });
  expect(readCode(token)).toEqual({ token });
  expect(readCode(`https://society.example/pass#${token}`)).toEqual({ token });
  for (const other of ["", "12345", "https://example.com/some-other-page"]) {
    expect(readCode(other)).toBeNull();
  }
});
