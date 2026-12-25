import type { Metadata } from "next";

import { WorkspacePicker } from "@/features/auth/workspace-picker";

export const metadata: Metadata = { title: "Choose a workspace" };

export default function Page() {
  return <WorkspacePicker />;
}
