import type { Metadata } from "next";

import { RunDetails } from "@/features/finance/run";

export const metadata: Metadata = { title: "Monthly bills" };

export default async function Page({ params }: PageProps<"/billing/[runId]">) {
  return <RunDetails id={(await params).runId} />;
}
