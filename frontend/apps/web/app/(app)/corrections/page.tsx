import type { Metadata } from "next";

import { Corrections } from "@/features/finance/corrections";

export const metadata: Metadata = { title: "Corrections" };

export default function Page() {
  return <Corrections />;
}
