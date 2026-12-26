import { ClubBills } from "@/features/clubs/bills";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Club bills");

export default async function Page({ params }: PageProps<"/clubs/[clubId]/bills">) {
  return <ClubBills id={(await params).clubId} />;
}
