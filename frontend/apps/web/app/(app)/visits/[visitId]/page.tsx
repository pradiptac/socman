import { VisitDetails } from "@/features/visitors/visit-details";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Visit");

export default async function Page({ params }: PageProps<"/visits/[visitId]">) {
  return <VisitDetails id={(await params).visitId} />;
}
