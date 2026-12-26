import { PassDetails } from "@/features/visitors/pass-details";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Invitation");

export default async function Page({ params }: PageProps<"/visitors/[passId]">) {
  return <PassDetails id={(await params).passId} />;
}
