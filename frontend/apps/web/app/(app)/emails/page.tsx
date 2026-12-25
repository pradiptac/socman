import type { Metadata } from "next";

import { Emails } from "@/features/messages/emails";

export const metadata: Metadata = { title: "Your emails" };

export default function Page() {
  return <Emails />;
}
