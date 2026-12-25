import type { Metadata } from "next";

import { Companies } from "@/features/management/companies";

export const metadata: Metadata = { title: "Companies" };

export default function Page() {
  return <Companies />;
}
