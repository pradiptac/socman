import type { Metadata } from "next";

import { Entries } from "@/features/finance/entries";

export const metadata: Metadata = { title: "Entries" };

export default function Page() {
  return <Entries />;
}
