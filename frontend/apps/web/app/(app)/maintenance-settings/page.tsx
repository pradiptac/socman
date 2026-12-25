import type { Metadata } from "next";

import { Settings } from "@/features/maintenance/settings";

export const metadata: Metadata = { title: "Maintenance settings" };

export default function Page() {
  return <Settings />;
}
