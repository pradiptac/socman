import type { Metadata } from "next";

import { Wording } from "@/features/messages/office";

export const metadata: Metadata = { title: "Wording of messages" };

export default function Page() {
  return <Wording />;
}
