import type { Metadata } from "next";

import { BookSettings } from "@/features/finance/settings";

export const metadata: Metadata = { title: "Settings of the accounts" };

export default function Page() {
  return <BookSettings />;
}
