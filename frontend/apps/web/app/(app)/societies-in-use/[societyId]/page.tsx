import { SocietyInUseDetails } from "@/features/support/in-use-details";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Societies in use");

export default async function Page({ params }: PageProps<"/societies-in-use/[societyId]">) {
  return <SocietyInUseDetails id={(await params).societyId} />;
}
