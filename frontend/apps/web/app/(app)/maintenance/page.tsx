import type { Metadata } from "next";

import { Tickets } from "@/features/maintenance/tickets";

export const metadata: Metadata = { title: "Maintenance requests" };

export default function Page() {
  return <Tickets />;
}
