import type { Metadata } from "next";

import { SetPasswordForm } from "@/features/auth/set-password-form";

export const metadata: Metadata = { title: "Choose a password" };

export default function Page() {
  return <SetPasswordForm />;
}
