import { BillDetails } from "@/features/purchasing/bills";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Bill of a vendor");

export default async function Page({ params }: PageProps<"/purchasing/bills/[billId]">) {
  return <BillDetails id={(await params).billId} />;
}
