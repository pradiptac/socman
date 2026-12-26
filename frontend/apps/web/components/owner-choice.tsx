"use client";

import { chooseBooks } from "@/features/finance/data";

type Owner = { club_id: string | null; name: string };

/** For people who work for a society and its clubs: whose records the screens show. */
export function OwnerChoice({
  label,
  societyId,
  owners,
  value,
}: {
  label: string;
  societyId: string;
  owners: Owner[];
  value: Owner;
}) {
  if (owners.length < 2) {
    return value.club_id ? (
      <p className="mb-3 print:hidden">
        {label} <strong>{value.name}</strong>
      </p>
    ) : null;
  }
  return (
    <label className="mb-3 flex flex-wrap items-center gap-x-3 print:hidden">
      {label}
      <select
        className="control w-auto max-w-full font-semibold"
        value={value.club_id ?? "society"}
        onChange={(event) => chooseBooks(societyId, event.target.value)}
      >
        {owners.map((owner) => (
          <option key={owner.club_id ?? "society"} value={owner.club_id ?? "society"}>
            {owner.name}
          </option>
        ))}
      </select>
    </label>
  );
}
