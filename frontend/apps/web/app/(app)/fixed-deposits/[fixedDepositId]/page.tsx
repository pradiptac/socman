import { FixedDepositDetails } from "@/features/finance/fixed-deposits";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Fixed deposit");

export default async function Page({ params }: PageProps<"/fixed-deposits/[fixedDepositId]">) {
  return <FixedDepositDetails id={(await params).fixedDepositId} />;
}
