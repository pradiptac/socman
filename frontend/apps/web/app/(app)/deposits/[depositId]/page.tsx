import { DepositDetails } from "@/features/finance/deposits";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Deposit");

export default async function Page({ params }: PageProps<"/deposits/[depositId]">) {
  return <DepositDetails id={(await params).depositId} />;
}
