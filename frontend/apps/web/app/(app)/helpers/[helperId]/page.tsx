import { HelperDetails } from "@/features/visitors/helper-details";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Household help");

export default async function Page({ params }: PageProps<"/helpers/[helperId]">) {
  return <HelperDetails id={(await params).helperId} />;
}
