import { DeleteAccountPage } from "@/features/legal/delete-account";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Delete your account");

export default async function Page({ searchParams }: PageProps<"/delete-account">) {
  const { done } = await searchParams;
  return <DeleteAccountPage done={done === "yes"} contact={process.env.CONTACT_EMAIL} />;
}
