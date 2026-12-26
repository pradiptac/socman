import { UnitDetails } from "@/features/property/unit-details";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Unit");

export default async function Page({ params }: PageProps<"/units/[unitId]">) {
  return <UnitDetails id={(await params).unitId} />;
}
