"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Circle, CircleCheck, CircleMinus } from "lucide-react";
import Link from "next/link";

import { Badge, Button, FormError, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, errorMessage, type SetupStep } from "@/lib/api/client";
import { numbers, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

const amount = numbers({});

/** What a society enters before it can use everything. The data says what is done, so nobody has to tick it. */
export function useSetup(enabled = true) {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["setup", societyId],
    enabled,
    staleTime: 0,
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/setup", { params: { path: { societyId } } })))
        .data,
  });
}

type Words = { title: string; why: string; there: (count: string) => string; link: string };

/** What the screen behind a step needs. Money is for the treasurer, who is somebody else than whoever enters the homes. */
const needs: Record<SetupStep["code"], string> = {
  homes: "property.unit.manage",
  people: "property.unit.manage",
  team: "iam.membership.manage",
  gates: "security.gate.manage",
  guards: "iam.membership.manage",
  emergency_numbers: "security.settings.manage",
  money_accounts: "finance.book.manage",
  charges: "finance.account.manage",
  opening_balances: "finance.invoice.create",
  first_bills: "finance.invoice.create",
  invitations: "resident.profile.manage",
};

const words = (): Record<SetupStep["code"], Words & { href: string }> => ({
  homes: {
    title: t("Enter the homes"),
    why: t("Every flat, house and shop. Bring them in from Excel, or type them in."),
    there: (count) => t("Homes: {count}", { count }),
    link: t("Bring in the homes"),
    href: "/bring-in?list=units",
  },
  people: {
    title: t("Enter owners and residents"),
    why: t("Each home needs its owner, who gets the bills. A home that is not sold yet has none."),
    there: (count) => t("People: {count}", { count }),
    link: t("Bring in the people"),
    href: "/bring-in?list=people",
  },
  team: {
    title: t("Invite the people of the office"),
    why: t(
      "At least two, such as a treasurer and an accountant. One enters what touches money, and another approves it.",
    ),
    there: (count) => t("In the office: {count}", { count }),
    link: t("Invite people"),
    href: "/people",
  },
  gates: {
    title: t("Add the gates"),
    why: t("Visitors, parcels and guards belong to a gate."),
    there: (count) => t("Gates: {count}", { count }),
    link: t("Add a gate"),
    href: "/gates",
  },
  guards: {
    title: t("Invite the guards"),
    why: t("Each guard has a login of their own, so that it is clear who let somebody in."),
    there: (count) => t("Guards: {count}", { count }),
    link: t("Invite guards"),
    href: "/people",
  },
  emergency_numbers: {
    title: t("Enter the emergency numbers"),
    why: t("Hospital, fire brigade, police and the lift company. They stand on the safety screen."),
    there: (count) => t("Numbers: {count}", { count }),
    link: t("Enter the numbers"),
    href: "/safety",
  },
  money_accounts: {
    title: t("Open the books"),
    why: t("With the bank account and the cash box of the society."),
    there: (count) => t("Bank accounts and cash boxes: {count}", { count }),
    link: t("Open the books"),
    href: "/book-settings",
  },
  charges: {
    title: t("Enter what homes pay"),
    why: t("Such as maintenance by area and the sinking fund. The bills follow from it."),
    there: (count) => t("Charges: {count}", { count }),
    link: t("Enter the charges"),
    href: "/billing",
  },
  opening_balances: {
    title: t("Bring in what is unpaid"),
    why: t(
      "What each home owed on the day your books here begin. Skip it if nobody owed anything.",
    ),
    there: (count) => t("Entries: {count}", { count }),
    link: t("Bring in unpaid dues"),
    href: "/bring-in?list=dues",
  },
  first_bills: {
    title: t("Send the first bills"),
    why: t("Prepare them, look at them, and let a second person approve them."),
    there: (count) => t("Bills sent: {count}", { count }),
    link: t("Prepare the bills"),
    href: "/billing",
  },
  invitations: {
    title: t("Invite the residents"),
    why: t("Last, when their details and the first bills are right."),
    there: (count) => t("With a login: {count}", { count }),
    link: t("Invite everyone"),
    href: "/bring-in?list=people",
  },
});

function missing({ code, missing: count }: SetupStep): string | undefined {
  if (count === 0) return undefined;
  switch (code) {
    case "people":
      return count === 1 ? t("1 home has no owner.") : t("{count} homes have no owner.", { count });
    case "team":
      return count === 1 ? t("One more person is needed.") : t("Two people are needed.");
    case "invitations":
      return count === 1
        ? t("1 person with an email address has no login yet.")
        : t("{count} people with an email address have no login yet.", { count });
  }
  return undefined;
}

export function Setup() {
  const { societyId, may } = useCurrent();
  const client = useQueryClient();
  const query = useSetup();
  const skip = useMutation({
    mutationFn: async (body: { code: string; skipped: boolean }) => {
      await call(
        api.POST("/societies/{societyId}/setup/skip", { params: { path: { societyId } }, body }),
      );
      await client.invalidateQueries({ queryKey: ["setup", societyId] });
    },
  });
  return (
    <>
      <PageHeader
        title={t("First steps")}
        intro={t(
          "What a new society enters, in an order that works well. Each step is done as soon as the data is there. You can take them in any order, skip some, and use everything meanwhile.",
        )}
      />
      <FormError message={skip.error ? errorMessage(skip.error) : undefined} />
      <Loaded query={query}>
        {(steps) => {
          const open = steps.filter((step) => step.status === "open").length;
          const all = words();
          return (
            <>
              <p role="status" className="mb-4 font-semibold">
                {open === 0
                  ? t("Nothing is open. The society is ready.")
                  : t("{done} of {all} steps are done or skipped.", {
                      done: steps.length - open,
                      all: steps.length,
                    })}
              </p>
              <Panel>
                <ol className="divide-y divide-border">
                  {steps.map((step) => {
                    const { title, why, there, link, href } = all[step.code];
                    const lacks = step.status === "done" ? undefined : missing(step);
                    return (
                      <li key={step.code} className="flex gap-4 px-4 py-4">
                        {step.status === "done" ? (
                          <CircleCheck
                            aria-hidden
                            className="mt-0.5 size-6 shrink-0 text-success"
                          />
                        ) : step.status === "skipped" ? (
                          <CircleMinus
                            aria-hidden
                            className="mt-0.5 size-6 shrink-0 text-muted-foreground"
                          />
                        ) : (
                          <Circle aria-hidden className="mt-0.5 size-6 shrink-0 text-primary" />
                        )}
                        <div className="min-w-0 flex-1 space-y-1">
                          <div className="flex flex-wrap items-center gap-x-3">
                            <h2 className="text-base">{title}</h2>
                            <Badge attention={step.status === "open"}>
                              {step.status === "done"
                                ? t("Done")
                                : step.status === "skipped"
                                  ? t("Skipped")
                                  : t("Open")}
                            </Badge>
                          </div>
                          <p>{why}</p>
                          {(step.count > 0 || lacks) && (
                            <p className="text-sm text-muted-foreground">
                              {[step.count > 0 && there(amount.format(step.count)), lacks]
                                .filter(Boolean)
                                .join(". ")}
                            </p>
                          )}
                          <div className="flex flex-wrap items-center gap-x-6">
                            {may(needs[step.code]) ? (
                              <Link href={href} className="link inline-flex min-h-11 items-center">
                                {link}
                              </Link>
                            ) : (
                              step.status === "open" && (
                                <p className="text-sm">
                                  {needs[step.code].startsWith("finance.")
                                    ? t("The treasurer does this.")
                                    : t("An administrator of the society does this.")}
                                </p>
                              )
                            )}
                            {step.status !== "done" && may("society.settings.manage") && (
                              <Button
                                variant="quiet"
                                busy={skip.isPending && skip.variables.code === step.code}
                                onClick={() =>
                                  skip.mutate({
                                    code: step.code,
                                    skipped: step.status === "open",
                                  })
                                }
                              >
                                {step.status === "open" ? t("Skip") : t("Take up again")}
                                <span className="sr-only">: {title}</span>
                              </Button>
                            )}
                          </div>
                        </div>
                      </li>
                    );
                  })}
                </ol>
              </Panel>
            </>
          );
        }}
      </Loaded>
    </>
  );
}
