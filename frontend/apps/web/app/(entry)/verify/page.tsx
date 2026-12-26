import { VerifyForm } from "@/features/auth/verify-form";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Enter your code");

export default function Page() {
  return <VerifyForm />;
}
