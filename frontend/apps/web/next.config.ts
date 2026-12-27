import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { join } from "node:path";

import type { NextConfig } from "next";

/** Lets only the script run that is in the page, as it was when the app was built. */
function offlineScript() {
  const page = readFileSync(join(process.cwd(), "public/offline.html"), "utf8");
  const script = /<script>([^]*?)<\/script>/.exec(page)![1]!;
  return `'sha256-${createHash("sha256").update(script).digest("base64")}'`;
}

const config: NextConfig = {
  output: "standalone",
  poweredByHeader: false,
  reactStrictMode: true,
  agentRules: false, // CLAUDE.md already points to the documentation.
  headers: async () => [
    {
      source: "/:path*",
      headers: [
        { key: "X-Content-Type-Options", value: "nosniff" },
        { key: "X-Frame-Options", value: "DENY" },
        { key: "Referrer-Policy", value: "same-origin" },
        { key: "Permissions-Policy", value: "camera=(self), microphone=(), geolocation=()" },
      ],
    },
    {
      // It carries its style and script inside, because nothing else can be loaded when it shows.
      source: "/offline.html",
      headers: [
        {
          key: "Content-Security-Policy",
          value: `default-src 'none'; style-src 'unsafe-inline'; script-src ${offlineScript()}; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'`,
        },
      ],
    },
  ],
};

export default config;
