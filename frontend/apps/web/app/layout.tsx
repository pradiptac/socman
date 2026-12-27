import type { Metadata, Viewport } from "next";
import { connection } from "next/server";
import type { ReactNode } from "react";

import { Providers } from "@/components/providers";
import { readerLanguage } from "@/lib/reader";

import "./globals.css";

export const metadata: Metadata = {
  title: { default: "CommunityOS", template: "%s, CommunityOS" },
  description: "Runs housing societies: people, roles and records.",
  robots: { index: false, follow: false },
};

export const viewport: Viewport = { themeColor: "#047a55" };

export default async function RootLayout({ children }: { children: ReactNode }) {
  await connection(); // The security policy needs a new nonce on every request.
  const language = await readerLanguage();
  return (
    <html lang={language}>
      <body>
        <Providers language={language} trial={process.env.TRIAL === "yes"}>
          {children}
        </Providers>
      </body>
    </html>
  );
}
