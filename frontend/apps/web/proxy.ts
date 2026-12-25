import { NextResponse, type NextRequest } from "next/server";

/**
 * Sets the content security policy and, in development, forwards API calls.
 *
 * In production API_URL is unset and the reverse proxy sends API calls to the API directly. Next.js must not
 * do it there: it passes on a client's own X-Forwarded-For, so anyone could choose the address that sign-in
 * limits and the audit trail see.
 */
export function proxy(request: NextRequest) {
  const { pathname, search } = request.nextUrl;
  if (process.env.API_URL && pathname.startsWith("/api/v1/")) {
    return NextResponse.rewrite(new URL(pathname + search, process.env.API_URL));
  }

  const nonce = Buffer.from(crypto.randomUUID()).toString("base64");
  const dev = process.env.NODE_ENV === "development";
  const policy = [
    "default-src 'self'",
    `script-src 'self' 'nonce-${nonce}' 'strict-dynamic'${dev ? " 'unsafe-eval'" : ""}`,
    `style-src 'self' ${dev ? "'unsafe-inline'" : `'nonce-${nonce}'`}`,
    `img-src 'self' data: ${storage()}`.trim(),
    "worker-src 'self'",
    "object-src 'none'",
    "base-uri 'none'",
    "form-action 'self'",
    "frame-ancestors 'none'",
  ].join("; ");

  const headers = new Headers(request.headers);
  headers.set("Content-Security-Policy", policy); // Next.js reads the nonce from here.
  const response = NextResponse.next({ request: { headers } });
  response.headers.set("Content-Security-Policy", policy);
  return response;
}

/** Photos come straight from the file storage, by signed links. No other place may supply images. */
function storage(): string {
  const address = process.env.S3_PUBLIC_ENDPOINT || process.env.S3_ENDPOINT;
  return address ? new URL(address).origin : "";
}

export const config = {
  matcher: [
    "/((?!_next/static|_next/image|icons/|sw.js|offline.html|manifest.webmanifest|favicon.ico).*)",
  ],
};
