import type { Metadata } from "next";

import { Comparison } from "@/features/finance/bank";

export const metadata: Metadata = { title: "Compare with the statement" };

export default async function Page({ params }: PageProps<"/comparisons/[comparisonId]">) {
  return <Comparison id={(await params).comparisonId} />;
}
