import type { AuditEvent } from "@/lib/api/client";

const actions: Record<string, string> = {
  "platform.tenant.create": "Created a customer account",
  "platform.tenant.update": "Edited a customer account",
  "platform.tenant.status": "Changed the status of a customer account",
  "tenant.society.create": "Added a society",
  "society.settings.update": "Changed society details",
  "iam.membership.create": "Added a person",
  "iam.membership.end": "Removed a person",
  "iam.role.assign": "Gave a role",
  "iam.role.revoke": "Took a role away",
};

/** An action in words. A new kind of event shows its code until it gets a sentence here. */
export function describe(event: Pick<AuditEvent, "action" | "outcome">): string {
  if (event.outcome === "denied") return `Was refused: ${event.action}`;
  const words = actions[event.action] ?? event.action;
  return event.outcome === "failure" ? `${words} (failed)` : words;
}

const capital = (words: string) =>
  (words.charAt(0).toUpperCase() + words.slice(1)).replaceAll("_", " ");

function inWords(value: unknown): string {
  if (typeof value !== "object" || value === null) return String(value);
  if ("from" in value && "to" in value) {
    return `${value.from || "empty"} became ${value.to || "empty"}`;
  }
  return JSON.stringify(value);
}

/** Details as label and value. IDs are left out: they are in the API for whoever has to trace them. */
export function facts(metadata: AuditEvent["metadata"]): [string, string][] {
  return Object.entries(metadata)
    .filter(([key, value]) => value !== null && value !== "" && !/(^|_)id$/.test(key))
    .map(([key, value]) => [
      capital(key),
      key === "role" ? capital(String(value)) : inWords(value),
    ]);
}

export function actor(event: Pick<AuditEvent, "actor_id" | "actor_name">): string {
  return event.actor_name ?? (event.actor_id ? "CommunityOS staff" : "System");
}
