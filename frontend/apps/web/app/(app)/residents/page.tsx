import type { Metadata } from "next";

import { Residents } from "@/features/residents/residents";

export const metadata: Metadata = { title: "Residents" };

export default function Page() {
  return <Residents />;
}
