import type { Metadata } from "next";

import { CorrectionDetails } from "@/features/finance/corrections";

export const metadata: Metadata = { title: "Correction" };

export default async function Page({ params }: PageProps<"/corrections/[correctionId]">) {
  return <CorrectionDetails id={(await params).correctionId} />;
}
