import type { Metadata } from "next";

import { ResidentDetails } from "@/features/residents/resident-details";

export const metadata: Metadata = { title: "Resident" };

export default async function Page({ params }: PageProps<"/residents/[residentId]">) {
  return <ResidentDetails id={(await params).residentId} />;
}
