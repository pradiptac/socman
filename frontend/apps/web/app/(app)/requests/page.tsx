import type { Metadata } from "next";

import { Requests } from "@/features/household/requests";

export const metadata: Metadata = { title: "Household requests" };

export default function Page() {
  return <Requests />;
}
