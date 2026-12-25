import type { Metadata } from "next";

import { PassDetails } from "@/features/visitors/pass-details";

export const metadata: Metadata = { title: "Invitation" };

export default async function Page({ params }: PageProps<"/visitors/[passId]">) {
  return <PassDetails id={(await params).passId} />;
}
