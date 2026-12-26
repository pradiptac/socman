"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";

import { Tabs } from "@/components/tabs";
import { Badge, Loaded } from "@/components/ui";
import { chooseBooks } from "@/features/finance/data";
import type { Club } from "@/lib/api/client";
import { t } from "@/lib/language";
import type { NavItem } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";

import { useClub } from "./data";

/** The screens of one club that the reader can use. */
export function clubScreens(club: Pick<Club, "id" | "can" | "membership">): NavItem[] {
  const can = (permission: string) => club.can.includes(permission);
  const at = `/clubs/${club.id}`;
  const screens: (NavItem | false)[] = [
    can("club.booking.checkin") && { href: `${at}/desk`, label: t("Reception") },
    { href: `${at}/book`, label: t("Book a place") },
    { href: `${at}/events`, label: t("Events and classes"), also: ["/club-events"] },
    can("club.membership.view") && { href: `${at}/members`, label: t("Members") },
    can("club.order.manage") && { href: `${at}/orders`, label: t("Restaurant"), also: ["/orders"] },
    can("maintenance.part.view") && { href: `${at}/stock`, label: t("Stock") },
    can("club.bill.view") && { href: `${at}/bills`, label: t("Bills"), also: ["/club-bills"] },
    can("club.membership.view") && { href: `${at}/report`, label: t("Report") },
    can("club.settings.manage") && { href: `${at}/settings`, label: t("Settings") },
  ];
  return screens.filter((screen) => screen !== false);
}

/** Where the work of a member of its staff begins. */
export const clubDesk = (club: Pick<Club, "id" | "can" | "membership">) =>
  clubScreens(club).find((screen) => !/\/(book|events)$/.test(screen.href))?.href ??
  `/clubs/${club.id}`;

/** Every screen about a club says which one it is, and leads to the others. */
export function InClub({
  id,
  children,
}: {
  /** Not known until the record on the screen has loaded. */
  id: string | undefined;
  children: (club: Club) => ReactNode;
}) {
  const { societyId } = useCurrent();
  const path = usePathname();
  const query = useClub(id);
  return (
    <Loaded query={query}>
      {(club) => (
        <>
          <div className="flex flex-wrap items-baseline justify-between gap-x-8 gap-y-1 print:hidden">
            {/* The first screen has the name as its heading. */}
            {path === `/clubs/${club.id}` ? (
              <span />
            ) : (
              <p className="mb-3 text-lg">
                <Link href={`/clubs/${club.id}`} className="link font-semibold">
                  {club.name}
                </Link>{" "}
                {club.status === "closed" && <Badge attention>{t("Closed")}</Badge>}
              </p>
            )}
            {club.can.includes("club.accounting.view") && (
              <Link
                href="/statements"
                className="link mb-3"
                onClick={() => chooseBooks(societyId, club.id)}
              >
                {t("Its accounts")}
              </Link>
            )}
          </div>
          <Tabs label={club.name} screens={clubScreens(club)} />
          {children(club)}
        </>
      )}
    </Loaded>
  );
}

/** What the reader may do in a club for everyone, and nothing while the account is suspended. */
export function useMayIn(club: { can: string[] } | undefined) {
  const { me } = useCurrent();
  return (permission: string) => !me.context.read_only && !!club?.can.includes(permission);
}
