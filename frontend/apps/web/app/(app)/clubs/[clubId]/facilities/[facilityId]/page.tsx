import { FacilityDetails } from "@/features/clubs/facility";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Facility");

export default async function Page({
  params,
}: PageProps<"/clubs/[clubId]/facilities/[facilityId]">) {
  const { clubId, facilityId } = await params;
  return <FacilityDetails clubId={clubId} id={facilityId} />;
}
