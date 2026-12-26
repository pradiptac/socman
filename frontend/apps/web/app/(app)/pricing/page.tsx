import type { Metadata } from "next";

import { Pricing } from "@/features/subscription/pricing";

export const metadata: Metadata = { title: "Plans and prices" };

export default function Page() {
  return <Pricing />;
}
