import type { Metadata } from "next";

import { Delivery } from "@/features/messages/office";

export const metadata: Metadata = { title: "Delivery of messages" };

export default function Page() {
  return <Delivery />;
}
