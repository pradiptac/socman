import type { Metadata } from "next";

import { Bills } from "@/features/purchasing/bills";

export const metadata: Metadata = { title: "Bills of vendors" };

export default function Page() {
  return <Bills />;
}
