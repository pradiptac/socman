import { PayerRunDetails } from "@/features/finance/payer-run";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Shops and others");

export default async function Page({ params }: PageProps<"/payers/bills/[runId]">) {
  return <PayerRunDetails id={(await params).runId} />;
}
