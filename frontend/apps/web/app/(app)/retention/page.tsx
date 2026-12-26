import type { Metadata } from "next";

import { RetentionPeriods } from "@/features/documents/retention";

export const metadata: Metadata = { title: "How long records are kept" };

export default function Page() {
  return <RetentionPeriods />;
}
