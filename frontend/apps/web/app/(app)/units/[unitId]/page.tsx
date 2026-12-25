import type { Metadata } from "next";

import { UnitDetails } from "@/features/property/unit-details";

export const metadata: Metadata = { title: "Unit" };

export default async function Page({ params }: PageProps<"/units/[unitId]">) {
  return <UnitDetails id={(await params).unitId} />;
}
