import type { Metadata } from "next";

import { MyBills } from "@/features/finance/dues";

export const metadata: Metadata = { title: "Your bills" };

export default function Page() {
  return <MyBills />;
}
