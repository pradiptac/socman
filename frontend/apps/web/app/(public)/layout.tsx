import Link from "next/link";
import type { ReactNode } from "react";

import { Plate } from "@/components/plate";
import { LanguageLinks } from "@/features/account/language";
import { LegalLinks } from "@/features/legal/links";

/** Pages to read without an account. */
export default function PublicLayout({ children }: { children: ReactNode }) {
  return (
    <div className="min-h-dvh bg-card">
      <header className="bg-linear-to-br from-[#effbf6] to-[#c5f1de] px-5 py-4">
        <Link href="/" className="inline-block">
          <Plate name="CommunityOS" className="w-fit px-4 py-2 text-lg" />
        </Link>
      </header>
      <main className="mx-auto w-full max-w-3xl px-5 py-8 sm:py-12">
        {children}
        <LanguageLinks />
        <LegalLinks />
      </main>
    </div>
  );
}
