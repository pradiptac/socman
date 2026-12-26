"use client";

import { Button } from "@/components/ui";
import { SearchField } from "@/components/search-field";
import { api, call } from "@/lib/api/client";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

export type ChosenAsset = { id: string; name: string; code?: string; place?: string | null };

/** Finds equipment by its number, name or place. */
export function AssetField({
  label = t("Equipment (optional)"),
  ...field
}: {
  label?: string;
  hint?: string;
  error?: string;
  value: ChosenAsset | null;
  onChange: (asset: ChosenAsset | null) => void;
}) {
  const { societyId } = useCurrent();
  return (
    <SearchField<ChosenAsset>
      {...field}
      label={label}
      placeholder={t("Number, name or place")}
      list={t("Equipment found")}
      another={t("Choose something else")}
      queryKey={["asset-search", societyId]}
      search={async (search) =>
        (
          await call(
            api.GET("/societies/{societyId}/assets", {
              params: { path: { societyId }, query: { search } },
            }),
          )
        ).data.filter((asset) => asset.status === "active")
      }
      describe={(asset) => [asset.name, asset.code ?? null, asset.place ?? null]}
    />
  );
}

/** Several of them, for a contract. */
export function AssetsField({
  error,
  value,
  onChange,
}: {
  error?: string;
  value: ChosenAsset[];
  onChange: (assets: ChosenAsset[]) => void;
}) {
  return (
    <div className="space-y-2">
      <AssetField
        label={t("Add equipment that it covers")}
        error={error}
        value={null}
        onChange={(asset) => {
          if (asset && !value.some((chosen) => chosen.id === asset.id)) onChange([...value, asset]);
        }}
      />
      {value.length > 0 && (
        <ul
          aria-label={t("Covers")}
          className="divide-y divide-border rounded-md border border-border"
        >
          {value.map((asset) => (
            <li key={asset.id} className="flex items-center justify-between gap-4 px-3">
              <span className="font-medium">{asset.name}</span>
              <Button
                variant="quiet"
                onClick={() => onChange(value.filter((chosen) => chosen.id !== asset.id))}
              >
                {t("Leave out")}
                <span className="sr-only"> {asset.name}</span>
              </Button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
