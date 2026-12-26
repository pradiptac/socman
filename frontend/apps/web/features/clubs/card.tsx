"use client";

import { useQuery } from "@tanstack/react-query";
import { QRCodeSVG } from "qrcode.react";
import { useState } from "react";

import { ActionDialog } from "@/components/forms";
import { Button, Dialog, Loaded, Notice } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { t } from "@/lib/language";

/** The card of a member, for the desk of the club or the gate to scan. */
export function ShowCard({
  person,
  clubName,
  onClose,
}: {
  person: { id: string; name: string; you: boolean };
  clubName: string;
  onClose: () => void;
}) {
  const [replacing, setReplacing] = useState(false);
  const [replaced, setReplaced] = useState(false);
  const params = { path: { clubPersonId: person.id } };
  const card = useQuery({
    queryKey: ["club-card", person.id],
    gcTime: 0,
    queryFn: async () => (await call(api.GET("/club-people/{clubPersonId}/card", { params }))).data,
  });
  if (replacing) {
    return (
      <ActionDialog
        title={t("Replace this card?")}
        confirm={t("Replace card")}
        onClose={() => setReplacing(false)}
        onSave={async () => {
          await call(api.POST("/club-people/{clubPersonId}/card", { params }));
          await card.refetch();
          setReplacing(false);
          setReplaced(true);
        }}
      >
        <p>
          {t("Do this if someone else has a picture of it. The present one stops working at once.")}
        </p>
      </ActionDialog>
    );
  }
  return (
    <Dialog
      title={person.you ? t("Your card") : t("Card of {name}", { name: person.name })}
      onClose={onClose}
    >
      <div className="space-y-4">
        {replaced && <Notice>{t("This is the new card. The one before no longer works.")}</Notice>}
        <Loaded query={card}>
          {({ code, name }) => (
            <div className="flex flex-col items-center gap-3 rounded-lg border border-border p-5 text-center">
              <QRCodeSVG
                value={code}
                size={240}
                marginSize={2}
                title={t("QR code of {name}", { name })}
              />
              <p>
                <span className="block text-xl font-semibold">{name}</span>
                <span className="text-muted-foreground">{clubName}</span>
              </p>
            </div>
          )}
        </Loaded>
        <p>{t("Show it at the desk of the club, or at the gate.")}</p>
      </div>
      <div className="mt-6 flex flex-wrap justify-end gap-3">
        <Button onClick={() => setReplacing(true)}>{t("Replace card")}</Button>
        <Button variant="primary" onClick={onClose}>
          {t("Done")}
        </Button>
      </div>
    </Dialog>
  );
}
