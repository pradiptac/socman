import type { Metadata } from "next";

import { VendorHome } from "@/features/purchasing/portal";

export const metadata: Metadata = { title: "Orders and bills" };

export default function Page() {
  return <VendorHome />;
}
