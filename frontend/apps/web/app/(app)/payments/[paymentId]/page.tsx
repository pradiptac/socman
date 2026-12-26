import { Receipt } from "@/features/finance/payments";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Receipt");

export default async function Page({ params }: PageProps<"/payments/[paymentId]">) {
  return <Receipt id={(await params).paymentId} />;
}
