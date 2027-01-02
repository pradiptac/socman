import { PayerDetails } from "@/features/finance/payer";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Shops and others");

export default async function Page({ params }: PageProps<"/payers/[payerId]">) {
  return <PayerDetails id={(await params).payerId} />;
}
