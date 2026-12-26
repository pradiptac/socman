import type { Metadata } from "next";

import { PurchasingSettings } from "@/features/purchasing/settings";

export const metadata: Metadata = { title: "Purchasing settings" };

export default function Page() {
  return <PurchasingSettings />;
}
