import type { Metadata } from "next";

import { Gates } from "@/features/gate/gates";

export const metadata: Metadata = { title: "Gates" };

export default function Page() {
  return <Gates />;
}
