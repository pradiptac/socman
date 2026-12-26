import { Desk } from "@/features/clubs/desk";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Reception");

export default async function Page({ params }: PageProps<"/clubs/[clubId]/desk">) {
  return <Desk id={(await params).clubId} />;
}
