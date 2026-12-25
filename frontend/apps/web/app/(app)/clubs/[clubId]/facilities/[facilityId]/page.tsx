import type { Metadata } from "next";

import { FacilityDetails } from "@/features/clubs/facility";

export const metadata: Metadata = { title: "Facility" };

export default async function Page({
  params,
}: PageProps<"/clubs/[clubId]/facilities/[facilityId]">) {
  const { clubId, facilityId } = await params;
  return <FacilityDetails clubId={clubId} id={facilityId} />;
}
