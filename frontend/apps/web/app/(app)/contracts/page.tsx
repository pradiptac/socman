import type { Metadata } from "next";

import { Contracts } from "@/features/maintenance/contracts";

export const metadata: Metadata = { title: "Contracts" };

export default function Page() {
  return <Contracts />;
}
