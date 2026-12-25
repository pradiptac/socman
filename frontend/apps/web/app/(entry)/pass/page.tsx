import type { Metadata } from "next";

import { PassPage } from "@/features/visitors/pass-page";

export const metadata: Metadata = { title: "Your gate pass" };

export default function Page() {
  return <PassPage />;
}
