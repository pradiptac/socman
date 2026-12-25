import type { Metadata } from "next";

import { Buildings } from "@/features/property/buildings";

export const metadata: Metadata = { title: "Buildings" };

export default function Page() {
  return <Buildings />;
}
