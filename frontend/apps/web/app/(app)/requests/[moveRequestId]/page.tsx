import type { Metadata } from "next";

import { RequestDetails } from "@/features/household/request-details";

export const metadata: Metadata = { title: "Household request" };

export default async function Page({ params }: PageProps<"/requests/[moveRequestId]">) {
  return <RequestDetails id={(await params).moveRequestId} />;
}
