import type { Metadata } from "next";

import { Statements } from "@/features/finance/statements";

export const metadata: Metadata = { title: "Statements" };

export default function Page() {
  return <Statements />;
}
