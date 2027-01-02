"use client";

import {
  Building2,
  Car,
  ReceiptIndianRupee,
  ReceiptText,
  UserRound,
  Wrench,
  type LucideIcon,
} from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { Command } from "cmdk";
import { useEffect, useState } from "react";

import { Loaded } from "@/components/ui";
import { api, call, type FoundRecord } from "@/lib/api/client";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

const kinds: Record<
  FoundRecord["kind"],
  { Icon: LucideIcon; name: () => string; href: (id: string, title: string) => string }
> = {
  home: { Icon: Building2, name: () => t("Home"), href: (id) => `/units/${id}` },
  person: { Icon: UserRound, name: () => t("Person"), href: (id) => `/residents/${id}` },
  bill: { Icon: ReceiptText, name: () => t("Bill"), href: (id) => `/bills/${id}` },
  payer_bill: {
    Icon: ReceiptIndianRupee,
    name: () => t("Bill"),
    href: (id) => `/payer-bills/${id}`,
  },
  request: { Icon: Wrench, name: () => t("Request"), href: (id) => `/maintenance/${id}` },
  vehicle: { Icon: Car, name: () => t("Vehicle"), href: () => "/vehicles" },
};

/** Two characters are enough to look, and one digit, because bills count from 1. */
const enough = (words: string) => words.length >= 2 || /^\d$/.test(words);

/** The server looks for nothing longer. */
const longest = 60;

/** What people typed, looked for a moment after they stop typing. Nothing of it is kept. */
export function Records({ typed, onOpen }: { typed: string; onOpen: (href: string) => void }) {
  const { societyId } = useCurrent();
  const [words, setWords] = useState("");
  useEffect(() => {
    const wait = setTimeout(() => setWords(typed), 250);
    return () => clearTimeout(wait);
  }, [typed]);
  const query = useQuery({
    queryKey: ["find", societyId, words],
    enabled: enough(words) && words.length <= longest,
    gcTime: 0,
    queryFn: async () =>
      (
        await call(
          api.POST("/societies/{societyId}/find", {
            params: { path: { societyId } },
            body: { words },
          }),
        )
      ).data,
  });
  if (!enough(typed)) return null;
  const nothing = (
    <p className="px-3 py-2 text-sm text-muted-foreground">
      {t("No home, person, bill, request or vehicle that you can see is called this.")}
    </p>
  );
  if (typed.length > longest) return nothing;
  // While somebody types on, the old answer would be wrong.
  if (words !== typed || query.isPending)
    return <p className="px-3 py-2 text-sm text-muted-foreground">{t("Looking…")}</p>;
  return (
    <Loaded query={query}>
      {(found) =>
        found.length === 0 ? (
          nothing
        ) : (
          <>
            {found.map((one) => {
              const { Icon, name, href } = kinds[one.kind];
              return (
                <Command.Item
                  key={one.id}
                  // With what was typed, so that the list keeps what the server found.
                  value={`${typed} ${one.kind} ${one.id}`}
                  onSelect={() => onOpen(href(one.id, one.title))}
                  className="flex min-h-11 cursor-pointer items-center gap-3 rounded-lg px-3 py-1 data-[selected=true]:bg-primary-soft data-[selected=true]:text-primary"
                >
                  <Icon aria-hidden className="size-4.5 shrink-0" />
                  <span className="min-w-0">
                    <span className="font-medium break-words">{one.title}</span>
                    {one.more && (
                      <span className="block text-sm text-muted-foreground">{one.more}</span>
                    )}
                  </span>
                  <span className="ml-auto text-sm text-muted-foreground">{name()}</span>
                </Command.Item>
              );
            })}
          </>
        )
      }
    </Loaded>
  );
}
