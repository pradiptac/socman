import type { Metadata } from "next";

import { Reports } from "@/features/finance/reports";

export const metadata: Metadata = { title: "Reports" };

export default function Page() {
  return <Reports />;
}
