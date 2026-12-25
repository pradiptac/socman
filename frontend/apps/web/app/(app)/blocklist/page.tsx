import type { Metadata } from "next";

import { Blocklist } from "@/features/gate/blocklist";

export const metadata: Metadata = { title: "Not let in" };

export default function Page() {
  return <Blocklist />;
}
