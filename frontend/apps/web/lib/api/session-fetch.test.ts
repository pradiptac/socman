import { describe, expect, it } from "vitest";

import { sessionFetch } from "./session-fetch";

const origin = "https://app.test";
const get = (path: string) => new Request(`${origin}/api/v1${path}`);

/** A server whose access cookie is valid or not, and whose refresh answers are given in advance. */
function server(options: { signedIn?: boolean; refresh?: number[] }) {
  let valid = options.signedIn ?? false;
  const answers = options.refresh ?? [];
  const log: string[] = [];
  const send = async (request: Request) => {
    const path = new URL(request.url).pathname.replace("/api/v1", "");
    log.push(path);
    await Promise.resolve();
    if (path === "/auth/refresh") {
      const status = answers.shift() ?? 401;
      valid ||= status === 204 || status === 409;
      return new Response(null, { status });
    }
    if (!valid) return new Response("{}", { status: 401 });
    return new Response(await request.text(), { status: 200 });
  };
  return { log, fetch: sessionFetch(send, () => origin, 0) };
}

describe("sessionFetch", () => {
  it("leaves the session alone while it is valid", async () => {
    const s = server({ signedIn: true });
    expect((await s.fetch(get("/me"))).status).toBe(200);
    expect(s.log).toEqual(["/me"]);
  });

  it("renews an expired session and sends the same body again", async () => {
    const s = server({ refresh: [204] });
    const response = await s.fetch(
      new Request(`${origin}/api/v1/iam/memberships`, { method: "POST", body: "content" }),
    );
    expect(await response.text()).toBe("content");
    expect(s.log).toEqual(["/iam/memberships", "/auth/refresh", "/iam/memberships"]);
  });

  it("renews once for parallel requests, because a refresh token works once", async () => {
    const s = server({ refresh: [204] });
    const all = await Promise.all(
      ["/me", "/iam/roles", "/audit/events"].map((p) => s.fetch(get(p))),
    );
    expect(all.map((r) => r.status)).toEqual([200, 200, 200]);
    expect(s.log.filter((p) => p === "/auth/refresh")).toHaveLength(1);
  });

  it("repeats the request when another tab won the race", async () => {
    const s = server({ refresh: [409] });
    expect((await s.fetch(get("/me"))).status).toBe(200);
  });

  it("reports the end of the session", async () => {
    const s = server({ refresh: [401] });
    expect((await s.fetch(get("/me"))).status).toBe(401);
    expect(s.log).toEqual(["/me", "/auth/refresh"]);
  });

  it("does not mistake a failing server for a sign-out", async () => {
    const s = server({ refresh: [502] });
    await expect(s.fetch(get("/me"))).rejects.toThrow("502");
  });

  it("does not try to renew after wrong credentials", async () => {
    const s = server({});
    expect((await s.fetch(get("/auth/login"))).status).toBe(401);
    expect(s.log).toEqual(["/auth/login"]);
  });
});
