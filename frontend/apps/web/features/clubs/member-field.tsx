"use client";

import { useMutation } from "@tanstack/react-query";
import { useState } from "react";

import { SearchField } from "@/components/search-field";
import { Button, FormError } from "@/components/ui";
import { Scanner } from "@/features/gate/code-field";
import { api, call, errorMessage } from "@/lib/api/client";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

import { isCard } from "./check";
import { standing } from "./words";

export type PickedMember = { id: string; name: string; about: string };

/** For staff: finds a member by name or number, or by their card. */
export function MemberField({
  clubId,
  label = t("Member"),
  hint,
  error,
  value,
  onChange,
}: {
  clubId: string;
  label?: string;
  hint?: string;
  error?: string;
  value: PickedMember | null;
  onChange: (member: PickedMember | null) => void;
}) {
  const { societyId } = useCurrent();
  const [scanning, setScanning] = useState(false);
  const read = useMutation({
    mutationFn: async (code: string) =>
      (
        await call(
          api.POST("/societies/{societyId}/club-check", {
            params: { path: { societyId } },
            body: { code },
          }),
        )
      ).data,
    onSuccess: (card) =>
      onChange({
        id: card.membership_id,
        name: card.name,
        about: [t("member {number}", { number: card.number }), standing(card)[0]].join(", "),
      }),
  });
  return (
    <div className="space-y-2">
      <SearchField<PickedMember>
        label={label}
        hint={hint}
        placeholder={t("Name or member number")}
        list={t("Members")}
        another={t("Choose another")}
        queryKey={["club-member-search", clubId]}
        search={async (search) =>
          (
            await call(
              api.GET("/clubs/{clubId}/memberships", {
                params: { path: { clubId }, query: { search } },
              }),
            )
          ).data
            .filter((m) => m.number !== null && m.state !== "ended")
            .slice(0, 20)
            .map((m) => ({
              id: m.id,
              name: m.name,
              about: [t("member {number}", { number: m.number }), m.company, standing(m)[0]]
                .filter(Boolean)
                .join(", "),
            }))
        }
        describe={(member) => [member.name, member.about]}
        error={error}
        value={value}
        onChange={onChange}
      />
      {!value && (
        <Button variant="quiet" busy={read.isPending} onClick={() => setScanning(true)}>
          {t("Scan their card")}
        </Button>
      )}
      <FormError message={read.error && !value ? errorMessage(read.error) : undefined} />
      {scanning && (
        <Scanner
          accepts={isCard}
          otherwise={t("This QR code is not a member card.")}
          byHand={t("search for the name")}
          onClose={() => setScanning(false)}
          onRead={(text) => {
            setScanning(false);
            if (text) read.mutate(text);
          }}
        />
      )}
    </div>
  );
}
