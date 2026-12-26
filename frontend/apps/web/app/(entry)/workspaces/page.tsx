import { WorkspacePicker } from "@/features/auth/workspace-picker";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Choose a workspace");

export default function Page() {
  return <WorkspacePicker />;
}
