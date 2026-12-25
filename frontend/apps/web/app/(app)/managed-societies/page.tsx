import type { Metadata } from "next";

import { ManagedSocieties } from "@/features/management/managed-societies";

export const metadata: Metadata = { title: "Societies of other accounts" };

export default function Page() {
  return <ManagedSocieties />;
}
