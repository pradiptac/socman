import type { ReactNode } from "react";

import { Plate } from "@/components/plate";
import { LanguageLinks } from "@/features/account/language";
import { LegalLinks } from "@/features/legal/links";
import { Facade } from "@/features/entry/facade";

/** The plate hangs on the front of the house. Beside it, or below it on a phone, is the door. */
export default function EntryLayout({ children }: { children: ReactNode }) {
  return (
    <main className="flex min-h-dvh flex-col bg-card lg:grid lg:grid-cols-[1.1fr_1fr]">
      <div className="relative grid h-52 place-items-center overflow-hidden bg-linear-to-br from-[#effbf6] to-[#c5f1de] lg:sticky lg:top-0 lg:h-dvh">
        <Facade className="absolute inset-0 size-full" />
        <Plate
          name="CommunityOS"
          className="relative w-fit rounded-2xl px-8 py-6 text-3xl shadow-lg lg:text-4xl"
        />
      </div>
      <div className="grid flex-1 px-5 py-8 sm:place-items-center sm:py-12">
        <div className="w-full max-w-md">
          {children}
          <LanguageLinks />
          <LegalLinks />
        </div>
      </div>
    </main>
  );
}
