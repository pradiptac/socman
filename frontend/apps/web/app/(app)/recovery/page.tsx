import type { Metadata } from "next";

import { Recoveries } from "@/features/recovery/recovery";

export const metadata: Metadata = { title: "Account recovery" };

export default function Page() {
  return <Recoveries />;
}
