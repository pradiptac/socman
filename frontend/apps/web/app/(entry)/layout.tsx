import type { ReactNode } from "react";

import { Plate } from "@/components/plate";

export default function EntryLayout({ children }: { children: ReactNode }) {
  return (
    <main className="painted-wall flex min-h-dvh flex-col items-center px-4 py-10 sm:justify-center">
      <div className="w-full max-w-md">
        <Plate name="CommunityOS" className="mx-auto w-fit px-12 py-5 text-4xl" />
        <div className="mt-8 rounded-lg bg-white p-6 shadow-[0_12px_32px_-12px_rgb(23_36_42/0.45)] sm:p-8">
          {children}
        </div>
      </div>
    </main>
  );
}
