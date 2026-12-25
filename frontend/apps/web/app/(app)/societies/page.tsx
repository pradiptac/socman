import type { Metadata } from "next";

import { Societies } from "@/features/societies/societies";

export const metadata: Metadata = { title: "Societies" };

export default function Page() {
  return <Societies />;
}
