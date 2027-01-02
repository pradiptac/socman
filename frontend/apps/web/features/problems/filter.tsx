import { t } from "@/lib/language";

/** Only what waits, or everything. */
export function Filter({ open, onChange }: { open: boolean; onChange: (open: boolean) => void }) {
  return (
    <label className="mb-4 flex min-h-11 w-fit items-center gap-3">
      <input
        type="checkbox"
        className="size-5 accent-primary"
        checked={open}
        onChange={(event) => onChange(event.target.checked)}
      />
      {t("Only those that wait for an answer")}
    </label>
  );
}
