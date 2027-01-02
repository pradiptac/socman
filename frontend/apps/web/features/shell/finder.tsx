"use client";

import { Command } from "cmdk";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { Dialog } from "@/components/ui";
import type { Me } from "@/lib/api/client";
import { t } from "@/lib/language";
import {
  financeScreens,
  findsRecords,
  maintenanceScreens,
  messageScreens,
  navigation,
  onlyGuard,
  onlyWorker,
  purchasingScreens,
  staffScreens,
  type NavItem,
} from "@/lib/navigation";

import { look } from "./places";
import { Records } from "./records";

/** All screens of the person, also those that lie beside each other behind one entry of the menu. */
export function allScreens(me: Me): { part: string; item: NavItem }[] {
  const can = (permission: string) => me.permissions.includes(permission);
  const main = navigation(me);
  const parts: [string, NavItem[]][] = [["", main]];
  if (me.context.kind === "society" && !onlyGuard(me) && !onlyWorker(me)) {
    parts.push(
      [t("Messages"), messageScreens(can)],
      [t("Maintenance"), maintenanceScreens(me)],
      [t("Accounts"), financeScreens(can)],
      [t("Purchasing"), purchasingScreens((permission) => can(`procurement.${permission}`))],
      [t("Staff"), staffScreens((permission) => can(`hr.${permission}`), false)],
    );
  }
  const seen = new Set<string>();
  return parts.flatMap(([part, items]) =>
    items
      // One that opens an entry of the menu is worth its own name, except where both are the same.
      .filter((item) => !seen.has(part + item.label) && !(part && main.some((m) => same(m, item))))
      .map((item) => {
        seen.add(part + item.label);
        return { part, item };
      }),
  );
}
const same = (a: NavItem, b: NavItem) => a.href === b.href && a.label === b.label;

export function Finder({ me, onClose }: { me: Me; onClose: () => void }) {
  const router = useRouter();
  const screens = allScreens(me);
  const main = navigation(me);
  const records = findsRecords(me);
  const [typed, setTyped] = useState("");
  const title = records ? t("Find a screen, home, person or bill") : t("Find a screen");
  return (
    <Dialog title={title} onClose={onClose} light>
      <Command label={title}>
        <Command.Input
          autoFocus
          value={typed}
          onValueChange={setTyped}
          placeholder={records ? t("A-101, a name, a bill number…") : t("Bills, parcels, roster…")}
          className="control"
        />
        <Command.List className="-mx-2 mt-3 h-80 max-h-[50dvh] overflow-y-auto overscroll-contain px-2">
          {records ? (
            <Records
              typed={typed.trim()}
              onOpen={(href) => {
                onClose();
                router.push(href);
              }}
            />
          ) : (
            <Command.Empty className="px-3 py-8 text-center text-muted-foreground">
              {t("There is no such screen for you here.")}
            </Command.Empty>
          )}
          {screens.map(({ part, item }) => {
            const { Icon } = look(part ? (main.find((m) => m.label === part) ?? item) : item);
            return (
              <Command.Item
                key={`${part}/${item.href}/${item.label}`}
                value={`${part} ${item.label}`}
                onSelect={() => {
                  onClose();
                  router.push(item.href);
                }}
                className="flex min-h-11 cursor-pointer items-center gap-3 rounded-lg px-3 data-[selected=true]:bg-primary-soft data-[selected=true]:text-primary"
              >
                <Icon aria-hidden className="size-4.5 shrink-0" />
                <span className="font-medium">{item.label}</span>
                {part && <span className="ml-auto text-sm text-muted-foreground">{part}</span>}
              </Command.Item>
            );
          })}
        </Command.List>
      </Command>
    </Dialog>
  );
}
