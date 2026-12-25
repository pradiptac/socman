import type { Metadata } from "next";

import { MembershipDetails } from "@/features/clubs/membership";

export const metadata: Metadata = { title: "Membership" };

export default async function Page({ params }: PageProps<"/club-memberships/[membershipId]">) {
  return <MembershipDetails id={(await params).membershipId} />;
}
