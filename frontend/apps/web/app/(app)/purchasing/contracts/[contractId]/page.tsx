import { VendorContractDetails } from "@/features/purchasing/contracts";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Contract");

export default async function Page({ params }: PageProps<"/purchasing/contracts/[contractId]">) {
  return <VendorContractDetails id={(await params).contractId} />;
}
