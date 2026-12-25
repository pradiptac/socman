import type { Metadata } from "next";

import { VisitDetails } from "@/features/visitors/visit-details";

export const metadata: Metadata = { title: "Visit" };

export default async function Page({ params }: PageProps<"/visits/[visitId]">) {
  return <VisitDetails id={(await params).visitId} />;
}
