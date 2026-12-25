import type { Metadata } from "next";

import { Bank } from "@/features/finance/bank";

export const metadata: Metadata = { title: "Bank and cash" };

export default function Page() {
  return <Bank />;
}
