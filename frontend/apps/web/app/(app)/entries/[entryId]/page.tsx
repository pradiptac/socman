import type { Metadata } from "next";

import { EntryDetails } from "@/features/finance/entries";

export const metadata: Metadata = { title: "Entry" };

export default async function Page({ params }: PageProps<"/entries/[entryId]">) {
  return <EntryDetails id={(await params).entryId} />;
}
