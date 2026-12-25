import type { Metadata } from "next";

import { HelperDetails } from "@/features/visitors/helper-details";

export const metadata: Metadata = { title: "Household help" };

export default async function Page({ params }: PageProps<"/helpers/[helperId]">) {
  return <HelperDetails id={(await params).helperId} />;
}
