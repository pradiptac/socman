import { SocietyDetails } from "@/features/societies/society-details";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Society details");

export default async function Page({ params }: PageProps<"/societies/[societyId]">) {
  return <SocietyDetails id={(await params).societyId} />;
}
