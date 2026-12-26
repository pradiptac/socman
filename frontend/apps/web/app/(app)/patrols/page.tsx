import type { Metadata } from "next";

import { Patrols } from "@/features/patrols/patrols";

export const metadata: Metadata = { title: "Patrols" };

export default function Page() {
  return <Patrols />;
}
