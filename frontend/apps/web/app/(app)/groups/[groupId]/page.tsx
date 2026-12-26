import { GroupDetails } from "@/features/groups/group";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Group");

export default async function Page({ params }: PageProps<"/groups/[groupId]">) {
  return <GroupDetails id={(await params).groupId} />;
}
