import type { OfflineBundle, OfflineEvent, OfflinePass } from "@/lib/api/client";
import { t } from "@/lib/language";

type OfflinePerson = NonNullable<OfflinePass["people"]>[number];

/** Someone who is inside as far as this device knows. */
export type Inside = {
  /** What a "left" event says about them. */
  who: Pick<OfflineEvent, "visit_id" | "entry_event_id">;
  key: string;
  /** What they can show to leave: any code of their pass, also one of another day. */
  credential_id: string | null;
  hashes: string[];
  name: string;
  units: string;
  party_size: number;
  since: string;
  /** Those of a group who are still inside. */
  people?: OfflinePerson[];
};

/** What a device can say about a code by itself. It never says that the household or the server agreed. */
export type Verdict =
  | { kind: "open"; pass: OfflinePass }
  | { kind: "inside"; person: Inside }
  | { kind: "refused"; why: "unknown" | "used" | "closed" | "nobody"; pass?: OfflinePass };

export function insideNow(bundle: OfflineBundle | undefined, events: OfflineEvent[]): Inside[] {
  const passes = new Map(bundle?.passes.map((pass) => [pass.credential_id, pass]));
  // Who of a group left with which visit. Without names everybody did.
  const left = new Map<string, Set<string> | "all">();
  for (const e of events.filter((e) => e.kind === "left")) {
    const key = (e.visit_id ?? e.entry_event_id)!;
    const before = left.get(key);
    if (!e.people?.length || before === "all") left.set(key, "all");
    else left.set(key, new Set([...(before ?? []), ...e.people]));
  }
  const stillInside = (person: Inside): Inside[] => {
    const gone = left.get(person.key);
    if (gone === "all") return [];
    if (!gone || !person.people) return [person];
    const people = person.people.filter((one) => !gone.has(one.id));
    return people.length ? [{ ...person, people, party_size: people.length }] : [];
  };
  const came: Inside[] = events
    .filter((event) => event.kind === "entered")
    .map((event) => {
      const pass = event.credential_id ? passes.get(event.credential_id) : undefined;
      return {
        who: { entry_event_id: event.id },
        key: event.id,
        credential_id: event.credential_id ?? null,
        hashes: [],
        name: pass?.name ?? event.visitor_name ?? t("A visitor"),
        units: pass?.units ?? "",
        party_size: event.people?.length ?? event.party_size ?? 1,
        since: event.at,
        people: event.people?.map((id) => named(bundle, id)),
      };
    });
  const before: Inside[] = (bundle?.inside ?? []).map((visit) => ({
    who: { visit_id: visit.visit_id },
    key: visit.visit_id,
    credential_id: visit.credential_id ?? null,
    hashes: [visit.token_hash, ...(visit.old_hashes ?? [])].filter((hash) => hash !== null),
    name: visit.name,
    units: visit.units,
    party_size: visit.party_size,
    since: visit.entered_at,
    people: visit.people ?? undefined,
  }));
  return [...came.reverse(), ...before].flatMap(stillInside);
}

function named(bundle: OfflineBundle | undefined, id: string): OfflinePerson {
  const lists = [...(bundle?.passes ?? []), ...(bundle?.inside ?? [])].map((one) => one.people);
  const known = lists.flatMap((people) => people ?? []).find((one) => one.id === id);
  return known ?? { id, name: t("A visitor") };
}

export function judge(
  bundle: OfflineBundle,
  events: OfflineEvent[],
  tokenHash: string,
  now: Date,
): Verdict {
  const pass = bundle.passes.find((one) => one.token_hash === tokenHash);
  const inside = insideNow(bundle, events);
  const person = inside.find(
    (one) => one.hashes.includes(tokenHash) || (pass && one.credential_id === pass.credential_id),
  );
  const opens = pass?.open.some(
    (span) => now >= new Date(span.from) && now.getTime() < Date.parse(span.until),
  );
  if (pass?.people) {
    // A group comes one after the other. Who is inside is not offered, and who left only on a pass for several visits.
    const visits = bundle.inside.filter((visit) => visit.credential_id === pass.credential_id);
    const came = events.filter((e) => e.credential_id === pass.credential_id);
    const away = new Set(
      pass.single_use
        ? came.flatMap((event) => event.people ?? [])
        : inside.flatMap((one) => one.people ?? []).map((one) => one.id),
    );
    const before = pass.single_use ? [] : visits.flatMap((visit) => visit.people ?? []);
    const people = [...pass.people, ...before].filter((one) => !away.has(one.id));
    if (opens && people.length > 0) return { kind: "open", pass: { ...pass, people } };
  }
  if (person) return { kind: "inside", person };
  if (!pass) return { kind: "refused", why: "unknown" };
  const used = events.some((e) => e.kind === "entered" && e.credential_id === pass.credential_id);
  if (pass.single_use && used) return { kind: "refused", why: "used", pass };
  if (pass.people && opens) return { kind: "refused", why: "nobody", pass };
  return opens ? { kind: "open", pass } : { kind: "refused", why: "closed", pass };
}

/** A bundle counts for a few hours. A clock before its beginning has been set back. */
export function bundleState(
  bundle: OfflineBundle | undefined,
  now: Date,
): "ready" | "over" | "wrong clock" | "none" {
  if (!bundle) return "none";
  if (now.getTime() < Date.parse(bundle.issued_at) - 120_000) return "wrong clock";
  return now.getTime() < Date.parse(bundle.expires_at) ? "ready" : "over";
}

/** A code as someone typed or scanned it: six digits, the token itself, or the link that holds it. */
export function readCode(typed: string): { code: string } | { token: string } | null {
  const text = typed.trim();
  const digits = text.replace(/[\s-]/g, "");
  if (/^\d{6}$/.test(digits)) return { code: digits };
  const token = text.slice(text.indexOf("#") + 1);
  return /^[\w-]{20,}$/.test(token) ? { token } : null;
}
