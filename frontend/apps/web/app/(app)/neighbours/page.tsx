import type { Metadata } from "next";

import { Neighbours } from "@/features/residents/neighbours";

export const metadata: Metadata = { title: "Neighbours" };

export default function Page() {
  return <Neighbours />;
}
