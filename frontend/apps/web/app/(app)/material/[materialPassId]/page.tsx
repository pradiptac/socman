import type { Metadata } from "next";

import { MaterialDetails } from "@/features/safety/material-details";

export const metadata: Metadata = { title: "Things that leave" };

export default async function Page({ params }: PageProps<"/material/[materialPassId]">) {
  return <MaterialDetails id={(await params).materialPassId} />;
}
