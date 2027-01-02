import { PayerBillDetails } from "@/features/finance/payer-bill";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Bill");

export default async function Page({ params }: PageProps<"/payer-bills/[billId]">) {
  return <PayerBillDetails id={(await params).billId} />;
}
