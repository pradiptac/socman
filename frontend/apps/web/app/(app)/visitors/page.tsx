import type { Metadata } from "next";

import { Visitors } from "@/features/visitors/visitors";

export const metadata: Metadata = { title: "Visitors" };

export default function Page() {
  return <Visitors />;
}
