import type { Metadata } from "next";

import { UnitAccount } from "@/features/finance/dues";

export const metadata: Metadata = { title: "Dues of a unit" };

export default async function Page({ params }: PageProps<"/dues/[unitId]">) {
  return <UnitAccount id={(await params).unitId} />;
}
