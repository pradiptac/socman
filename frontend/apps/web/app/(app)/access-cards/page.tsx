import type { Metadata } from "next";

import { AccessCards } from "@/features/devices/cards";

export const metadata: Metadata = { title: "Gate cards" };

export default function Page() {
  return <AccessCards />;
}
