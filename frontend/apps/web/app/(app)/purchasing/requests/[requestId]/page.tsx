import type { Metadata } from "next";

import { RequestDetails } from "@/features/purchasing/requests";

export const metadata: Metadata = { title: "Request" };

export default async function Page({ params }: PageProps<"/purchasing/requests/[requestId]">) {
  return <RequestDetails id={(await params).requestId} />;
}
