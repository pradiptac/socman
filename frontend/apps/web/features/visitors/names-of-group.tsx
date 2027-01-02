import { t } from "@/lib/language";

/** Who belongs to a group, and what is known of each. */
export function NamesOfGroup({ rows }: { rows: [name: string, state: string][] }) {
  return (
    <div>
      <h2 className="mb-2 text-base font-medium">{t("Names of the group")}</h2>
      <ul className="divide-y divide-border rounded-lg border border-border">
        {rows.map(([name, state]) => (
          <li key={name} className="flex flex-wrap justify-between gap-x-6 px-3 py-2">
            <span className="break-words">{name}</span>
            <span className="text-sm text-muted-foreground">{state}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}
