import type { Metadata } from "next";

import { Bills } from "@/features/finance/bill";

export const metadata: Metadata = { title: "Bills" };

export default function Page() {
  return <Bills />;
}
