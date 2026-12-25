/** Returns a path inside this site, so that a crafted `next` cannot send people elsewhere after sign-in. */
export function safePath(next: string | null | undefined): string {
  if (!next?.startsWith("/")) return "/";
  try {
    const url = new URL(next, "http://site.invalid");
    return url.host === "site.invalid" ? url.pathname + url.search : "/";
  } catch {
    return "/";
  }
}
