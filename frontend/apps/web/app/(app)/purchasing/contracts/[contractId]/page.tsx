import type { Metadata } from "next";

import { VendorContractDetails } from "@/features/purchasing/contracts";

export const metadata: Metadata = { title: "Contract" };

export default async function Page({ params }: PageProps<"/purchasing/contracts/[contractId]">) {
  return <VendorContractDetails id={(await params).contractId} />;
}
