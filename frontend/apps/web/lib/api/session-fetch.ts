type Send = (request: Request) => Promise<Response>;

/** Answers to these are final. A 401 here means wrong credentials or no session, not an old token. */
const final = /\/api\/v1\/auth\/(login|logout|refresh|password\/)/;

const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * Sends requests and renews the session when the access cookie has expired.
 *
 * A refresh token works once, so parallel requests share one renewal. `409` means another tab renewed the
 * session a moment ago; its new cookies are shared with this tab, so repeating the request is enough.
 */
export function sessionFetch(send: Send, origin: () => string, raceDelay = 300): Send {
  let renewal: Promise<boolean> | undefined;

  async function renew() {
    const response = await send(
      new Request(new URL("/api/v1/auth/refresh", origin()), { method: "POST" }),
    );
    if (response.status === 409) await wait(raceDelay);
    // Any other failure than "no session" is temporary and must not look like a sign-out.
    if (!response.ok && response.status !== 409 && response.status !== 401) {
      throw new TypeError(`Session renewal failed with status ${response.status}`);
    }
    return response.status !== 401;
  }

  return async (request) => {
    if (final.test(request.url)) return send(request);
    const again = request.clone(); // A request body can be sent only once.
    const response = await send(request);
    if (response.status !== 401) return response;
    renewal ??= renew().finally(() => (renewal = undefined));
    return (await renewal) ? send(again) : response;
  };
}
