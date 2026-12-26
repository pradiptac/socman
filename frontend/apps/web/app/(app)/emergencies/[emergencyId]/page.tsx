import { EmergencyDetails } from "@/features/safety/emergency";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Alarm");

export default async function Page({ params }: PageProps<"/emergencies/[emergencyId]">) {
  return <EmergencyDetails id={(await params).emergencyId} />;
}
