import type { Metadata } from "next";

import { MyDetails } from "@/features/residents/my-details";

export const metadata: Metadata = { title: "Your details" };

export default function Page() {
  return <MyDetails />;
}
