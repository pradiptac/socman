import type { Metadata } from "next";

import { VendorContracts } from "@/features/purchasing/contracts";

export const metadata: Metadata = { title: "Contracts" };

export default function Page() {
  return <VendorContracts />;
}
