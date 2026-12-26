/** Returns a path inside this site, so that a crafted `next` cannot send people elsewhere after sign-in. */
export function safePath(next: string | null | undefined): string {
  if (!next?.startsWith("/")) return "/";
  try {
    const url = new URL(next, "http://site.invalid");
    // The parser takes "." and ".." out, which can leave two slashes: the address of another site.
    const inside = url.host === "site.invalid" && !url.pathname.startsWith("//");
    return inside ? url.pathname + url.search : "/";
  } catch {
    return "/";
  }
}
