import type { Metadata } from "next";

import { Dues } from "@/features/finance/dues";

export const metadata: Metadata = { title: "Dues" };

export default function Page() {
  return <Dues />;
}
