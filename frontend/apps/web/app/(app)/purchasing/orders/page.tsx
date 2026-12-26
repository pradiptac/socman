import type { Metadata } from "next";

import { Orders } from "@/features/purchasing/orders";

export const metadata: Metadata = { title: "Orders" };

export default function Page() {
  return <Orders />;
}
