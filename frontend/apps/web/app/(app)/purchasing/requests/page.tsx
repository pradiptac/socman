import type { Metadata } from "next";

import { Requests } from "@/features/purchasing/requests";

export const metadata: Metadata = { title: "Requests" };

export default function Page() {
  return <Requests />;
}
