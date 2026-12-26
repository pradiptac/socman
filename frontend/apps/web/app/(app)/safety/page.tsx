import type { Metadata } from "next";

import { Safety } from "@/features/safety/safety";

export const metadata: Metadata = { title: "Safety" };

export default function Page() {
  return <Safety />;
}
