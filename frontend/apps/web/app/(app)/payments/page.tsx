import type { Metadata } from "next";

import { Payments } from "@/features/finance/payments";

export const metadata: Metadata = { title: "Payments" };

export default function Page() {
  return <Payments />;
}
