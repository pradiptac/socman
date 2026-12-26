import type { Metadata } from "next";

import { Documents } from "@/features/documents/documents";

export const metadata: Metadata = { title: "Documents" };

export default function Page() {
  return <Documents />;
}
