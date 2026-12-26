"use client";

import { useMutation } from "@tanstack/react-query";
import Link from "next/link";
import { useId, useState, type ReactNode } from "react";

import { Button, FormError, Notice, PageHeader, Panel } from "@/components/ui";
import { Scanner } from "@/features/gate/code-field";
import { api, call, errorMessage, type ClubCardResult } from "@/lib/api/client";
import { formatDay } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

import { states } from "./words";

/** What a member card holds. Whether it is a real one, the API says. */
export const isCard = (text: string) => /^club\.[0-9a-f-]{36}\.\d+\.[0-9a-f]+$/.test(text.trim());

/** For guards: whether someone who shows the card of a club may come in. */
export function ClubCards() {
  return (
    <>
      <PageHeader
        title={t("Club cards")}
        intro={t("Check whether someone is a member of a club.")}
      />
      <CardCheck />
    </>
  );
}

/** Reads a member card with the camera, or with a hand scanner that types what it reads. */
export function CardCheck({
  children,
}: {
  /** What can be done for the member whose card was read. */
  children?: (card: ClubCardResult, again: () => void) => ReactNode;
}) {
  const { societyId } = useCurrent();
  const id = useId();
  const [typed, setTyped] = useState("");
  const [scanning, setScanning] = useState(false);
  const check = useMutation({
    mutationFn: async (code: string) =>
      (
        await call(
          api.POST("/societies/{societyId}/club-check", {
            params: { path: { societyId } },
            body: { code },
          }),
        )
      ).data,
  });
  const read = (text: string) => {
    setTyped("");
    if (text.trim()) check.mutate(text.trim());
  };
  const card = check.isPending ? undefined : check.data;
  return (
    <Panel className="space-y-5 p-4 sm:p-6">
      <form
        className="flex flex-wrap items-end gap-3"
        onSubmit={(event) => {
          event.preventDefault();
          read(typed);
        }}
      >
        <div className="min-w-0 flex-1 basis-60">
          <label htmlFor={id} className="block text-lg font-semibold">
            {t("Member card")}
          </label>
          <p id={`${id}-hint`} className="mb-1 text-sm text-muted-foreground">
            {t("Scan it here with a hand scanner, or use the camera.")}
          </p>
          <input
            id={id}
            className="control min-h-14"
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            aria-describedby={`${id}-hint`}
            value={typed}
            onChange={(event) => setTyped(event.target.value)}
          />
        </div>
        <Button type="submit" busy={check.isPending} className="min-h-14 text-lg max-sm:flex-1">
          {t("Check card")}
        </Button>
        <Button
          variant="primary"
          className="min-h-14 text-lg max-sm:flex-1"
          onClick={() => setScanning(true)}
        >
          {t("Scan with the camera")}
        </Button>
      </form>
      <FormError message={check.error ? errorMessage(check.error) : undefined} />
      {card && (
        <>
          <Answer card={card} />
          {children?.(card, () => check.mutate(check.variables!))}
        </>
      )}
      {scanning && (
        <Scanner
          accepts={isCard}
          otherwise={t("This QR code is not a member card.")}
          byHand={t("find the member in the list")}
          onClose={() => setScanning(false)}
          onRead={(text) => {
            setScanning(false);
            read(text);
          }}
        />
      )}
    </Panel>
  );
}

function Answer({ card }: { card: ClubCardResult }) {
  const { can } = useCurrent();
  const good = card.state === "current";
  return (
    <Notice tone={good ? "info" : "error"}>
      <p className="text-2xl font-semibold">
        {good
          ? t("{name} is a member", { name: card.name })
          : t("Not valid: {value}", { value: states[card.state].toLowerCase() })}
      </p>
      <p>
        {[
          !good && card.name,
          card.club_name,
          card.number && t("member {number}", { number: card.number }),
          card.plan_name,
          card.last_day &&
            (good
              ? t("until {day}", { day: formatDay(card.last_day) })
              : t("last day {day}", { day: formatDay(card.last_day) })),
        ]
          .filter(Boolean)
          .join(", ")}
      </p>
      {good && card.blocked && <p>{t("A bill is late, so nothing new can be booked.")}</p>}
      {can("club.membership.view") && (
        <Link href={`/club-memberships/${card.membership_id}`} className="link">
          {t("Open the membership")}
        </Link>
      )}
    </Notice>
  );
}
