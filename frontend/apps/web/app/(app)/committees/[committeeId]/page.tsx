import type { Metadata } from "next";

import { CommitteeDetails } from "@/features/governance/committees";

export const metadata: Metadata = { title: "Committee" };

export default async function Page({ params }: PageProps<"/committees/[committeeId]">) {
  return <CommitteeDetails id={(await params).committeeId} />;
}
