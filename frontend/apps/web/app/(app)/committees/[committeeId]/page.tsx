import { CommitteeDetails } from "@/features/governance/committees";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Committee");

export default async function Page({ params }: PageProps<"/committees/[committeeId]">) {
  return <CommitteeDetails id={(await params).committeeId} />;
}
