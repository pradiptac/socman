import { ForgotPasswordForm } from "@/features/auth/forgot-password-form";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Reset your password");

export default function Page() {
  return <ForgotPasswordForm />;
}
