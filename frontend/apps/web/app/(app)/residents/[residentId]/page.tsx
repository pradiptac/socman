import { ResidentDetails } from "@/features/residents/resident-details";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Resident");

export default async function Page({ params }: PageProps<"/residents/[residentId]">) {
  return <ResidentDetails id={(await params).residentId} />;
}
