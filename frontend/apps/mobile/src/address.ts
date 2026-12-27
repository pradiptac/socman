/** Where an address may open. */
export type Way = "inside" | "outside" | "nowhere";

// What leads to other apps of the phone: calls, emails, payments and pages of others. Anything else, such as
// `intent:` and `file:`, could make the phone do what its owner did not ask for.
const others = new Set(["https:", "tel:", "mailto:", "sms:", "upi:"]);

export function wayOf(address: string, home: string): Way {
  if (address === "about:blank") return "inside";
  let to: URL;
  try {
    to = new URL(address);
  } catch {
    return "nowhere";
  }
  if (to.origin === home && to.origin !== "null" && !to.username && !to.password) return "inside";
  // Files come from a storage of their own, which has no https on the computer of a developer.
  const local = home.startsWith("http:") && to.protocol === "http:";
  return others.has(to.protocol) || local ? "outside" : "nowhere";
}

/** The screen that a message or a link names, as a full address, or null if it is not one of ours. */
export function screenAt(path: unknown, home: string): string | null {
  if (typeof path !== "string" || path.length > 2000) return null;
  try {
    const to = new URL(path, home);
    return wayOf(to.href, home) === "inside" ? to.href : null;
  } catch {
    return null;
  }
}
