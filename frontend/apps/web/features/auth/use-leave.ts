import { clearDevice } from "@/features/gate/offline/sync";
import { forgetDrafts } from "@/features/maintenance/use-draft";
import { forgetReminder } from "@/features/messages/app";
import { useSignOut } from "@/lib/session";

/** Signs out and takes what this person left on the device with them. */
export function useLeave() {
  const signOut = useSignOut();
  return async () => {
    forgetDrafts();
    // Entries that cannot be sent now stay, encrypted, for the next guard.
    await clearDevice().catch(() => {});
    await forgetReminder().catch(() => {});
    await signOut();
  };
}
