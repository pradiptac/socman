import type { Metadata } from "next";

import { Material } from "@/features/safety/material";

export const metadata: Metadata = { title: "Things that leave" };

export default function Page() {
  return <Material />;
}
