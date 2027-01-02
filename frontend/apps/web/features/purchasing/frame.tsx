"use client";

import Link from "next/link";
import type { ReactNode } from "react";

import { Big } from "@/components/figures";
import { OwnerChoice } from "@/components/owner-choice";
import { Tabs } from "@/components/tabs";
import { Badge, Loaded, Notice, PageHeader, Panel, Prose } from "@/components/ui";
import type { PurchaseApproval, PurchaseBudget, PurchasingPlace } from "@/lib/api/client";
import { formatDateTime, formatMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { purchasingScreens } from "@/lib/navigation";

import { usePlaces } from "./data";
import type { State } from "./words";

export function PurchasingTabs({ bookId }: { bookId?: string }) {
  const { places, place, societyId, can } = usePlaces(bookId);
  if (!place) return null;
  return (
    <>
      <OwnerChoice
        label={t("Purchases of")}
        societyId={societyId}
        owners={bookId ? [place] : places}
        value={place}
      />
      <Tabs label={t("Purchasing")} screens={purchasingScreens(can)} />
    </>
  );
}

/** A screen about the purchases of one place. Without books there is no place to buy for. */
export function InPlace({
  title,
  children,
}: {
  title: string;
  children: (place: PurchasingPlace) => ReactNode;
}) {
  const { query, place } = usePlaces();
  return (
    <>
      <PurchasingTabs />
      <Loaded query={query}>
        {() =>
          place ? (
            children(place)
          ) : (
            <PageHeader
              title={title}
              intro={t(
                "Nothing can be bought here yet, because the books are not open. The treasurer opens them under “Accounts”.",
              )}
            />
          )
        }
      </Loaded>
    </>
  );
}

export function StateBadge({ state: [words, attention] }: { state: State }) {
  return <Badge attention={attention}>{words}</Badge>;
}

/** Lists begin with what still needs somebody. */
export function OpenOnly({
  all,
  onChange,
  words,
}: {
  all: boolean;
  onChange: (all: boolean) => void;
  words: string;
}) {
  return (
    <label className="mb-4 flex min-h-11 items-center gap-2">
      <input
        type="checkbox"
        className="size-5 accent-primary"
        checked={all}
        onChange={(event) => onChange(event.target.checked)}
      />
      {words}
    </label>
  );
}

/** The first line of a page about one record: the amount, large, and how it stands. */
export function Headline({
  minor,
  currency,
  state,
  children,
}: {
  minor: number;
  currency: string;
  state: State;
  children?: ReactNode;
}) {
  return (
    <p className="flex flex-wrap items-center gap-x-4 gap-y-1">
      <Big className="text-4xl">{formatMoney(minor, currency)}</Big>
      <StateBadge state={state} />
      {children}
    </p>
  );
}

export function Back({ href, children }: { href: string; children: ReactNode }) {
  return (
    <p className="mb-4">
      <Link href={href} className="link">
        {children}
      </Link>
    </p>
  );
}

/** Says when a purchase goes over the budget of its account. It stops nobody. */
export function BudgetNote({
  budget,
  account,
  currency,
}: {
  budget: PurchaseBudget | null;
  account: string;
  currency: string;
}) {
  if (!budget || budget.budget_minor === null) return null;
  const money = (minor: number) => formatMoney(minor, currency);
  const used = t(
    "Of {budget_minor} for {account} in {year}, {spent_minor} is spent and {promised_minor} is ordered.",
    {
      budget_minor: money(budget.budget_minor),
      account,
      year: budget.year,
      spent_minor: money(budget.spent_minor),
      promised_minor: money(budget.promised_minor),
    },
  );
  return budget.over_minor > 0 ? (
    <Notice tone="warning">
      <strong>
        {t("This goes over the budget by {over_minor}.", { over_minor: money(budget.over_minor) })}
      </strong>{" "}
      {used}
    </Notice>
  ) : (
    <p className="text-muted-foreground">{t("{used} This fits in the budget.", { used })}</p>
  );
}

const outcomes = {
  get pending() {
    return t("Waits");
  },
  get approved() {
    return t("Approved");
  },
  get rejected() {
    return t("Not approved");
  },
  get withdrawn() {
    return t("Taken back");
  },
};

/** Who has approved something and who still has to, in their order. */
export function ApprovalSteps({
  approval,
  bookId,
  waiting,
}: {
  approval: PurchaseApproval;
  bookId: string;
  waiting: boolean;
}) {
  const steps = approval.decisions.toReversed();
  const taken = steps.filter((step) => step.status === "approved").length;
  const ofClub = !!usePlaces(bookId).place?.club_id;
  const whose = (step: number) => {
    if (ofClub) return step === 0 ? t("the club") : t("a second person of the club");
    return step === 0 ? t("the treasurer") : t("the president");
  };
  return (
    <Panel className="p-6">
      <h2 className="mb-3">{t("Approval")}</h2>
      <ol className="space-y-3">
        {steps.map((step, i) => (
          <li key={i} className="rounded-lg bg-muted px-3 py-2">
            <strong>{outcomes[step.status]}</strong>{" "}
            {step.status === "pending" ? (
              <>{t("for {value}", { value: whose(taken) })}</>
            ) : (
              <>
                {t("by {decided_by}{decided_at}", {
                  decided_by: step.decided_by,
                  decided_at: step.decided_at && `, ${formatDateTime(step.decided_at)}`,
                })}
              </>
            )}
            {step.reason && <p>{step.reason}</p>}
          </li>
        ))}
        {waiting && taken + 1 < approval.needed && (
          <li className="rounded-lg bg-muted px-3 py-2 text-muted-foreground">
            {t("Then {value}", { value: whose(taken + 1) })}
          </li>
        )}
      </ol>
      {waiting && (
        <p className="mt-3 text-sm text-muted-foreground">
          {t("Nobody approves what they asked for or ordered, and nobody approves twice.")}
        </p>
      )}
    </Panel>
  );
}

/** A reason that somebody had to write down. */
export function Explained({ title, children }: { title: string; children: string }) {
  return (
    <div>
      <p className="text-sm text-muted-foreground">{title}</p>
      <Prose>{children}</Prose>
    </div>
  );
}
