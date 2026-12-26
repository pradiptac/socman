import { SetPasswordForm } from "@/features/auth/set-password-form";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Choose a password");

export default function Page() {
  return <SetPasswordForm />;
}
