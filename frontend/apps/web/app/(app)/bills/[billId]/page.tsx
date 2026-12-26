import { BillDetails } from "@/features/finance/bill";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Bill");

export default async function Page({ params }: PageProps<"/bills/[billId]">) {
  return <BillDetails id={(await params).billId} />;
}
