import type { Metadata } from "next";

import { Orders } from "@/features/clubs/orders";

export const metadata: Metadata = { title: "Orders" };

export default async function Page({ params }: PageProps<"/clubs/[clubId]/orders">) {
  return <Orders id={(await params).clubId} />;
}
