import type { Metadata } from "next";

import { Units } from "@/features/property/units";

export const metadata: Metadata = { title: "Units" };

export default function Page() {
  return <Units />;
}
