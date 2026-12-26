import { UnitAccount } from "@/features/finance/dues";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Dues of a unit");

export default async function Page({ params }: PageProps<"/dues/[unitId]">) {
  return <UnitAccount id={(await params).unitId} />;
}
