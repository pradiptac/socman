import { ClubBillDetails } from "@/features/clubs/bill";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Bill");

export default async function Page({ params }: PageProps<"/club-bills/[billId]">) {
  return <ClubBillDetails id={(await params).billId} />;
}
