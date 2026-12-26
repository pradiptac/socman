import type { Metadata } from "next";

import { Vendors } from "@/features/purchasing/vendors";

export const metadata: Metadata = { title: "Vendors" };

export default function Page() {
  return <Vendors />;
}
