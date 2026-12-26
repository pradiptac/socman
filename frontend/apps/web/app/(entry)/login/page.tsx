import { LoginForm } from "@/features/auth/login-form";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Sign in");

export default function Page() {
  return <LoginForm />;
}
