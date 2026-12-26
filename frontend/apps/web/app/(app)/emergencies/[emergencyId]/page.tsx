import type { Metadata } from "next";

import { EmergencyDetails } from "@/features/safety/emergency";

export const metadata: Metadata = { title: "Alarm" };

export default async function Page({ params }: PageProps<"/emergencies/[emergencyId]">) {
  return <EmergencyDetails id={(await params).emergencyId} />;
}
