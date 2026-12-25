import type { Metadata } from "next";

import { SocietyDetails } from "@/features/societies/society-details";

export const metadata: Metadata = { title: "Society details" };

export default async function Page({ params }: PageProps<"/societies/[societyId]">) {
  return <SocietyDetails id={(await params).societyId} />;
}
