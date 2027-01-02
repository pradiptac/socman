"use client";

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, Input } from "@/components/forms";
import { Badge, Button, Empty, Field, Loaded, Panel, Section } from "@/components/ui";
import { api, call, type Book, type MonthlyBudget } from "@/lib/api/client";
import { optionalMoney } from "@/lib/forms";
import { formatMoney, formatMonth, today, typedMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";
import { accountName } from "@/lib/standard-names";

import { useBooks } from "./data";

type Line = MonthlyBudget["lines"][number];
const everything = "all";

/** The plan of a year month by month, beside what was spent. */
export function BudgetByMonth({ book, yearId }: { book: Book; yearId: string }) {
  const { may } = useBooks();
  const [account, setAccount] = useState(everything);
  const { open, done, show, close, finish } = useDialogs<{
    name: "edit";
    plan: MonthlyBudget;
    line: Line;
  }>();
  const query = useQuery({
    queryKey: ["budget-months", book.id, yearId],
    queryFn: async () =>
      (
        await call(
          api.GET("/books/{bookId}/budget-months", {
            params: { path: { bookId: book.id }, query: { year_id: yearId } },
          }),
        )
      ).data,
  });
  const money = (minor: number) => formatMoney(minor, book.currency, false);
  return (
    <div className="mt-10">
      <Done message={done} />
      <Loaded query={query}>
        {(plan) => {
          const planned = plan.lines.filter((line) => line.budget_minor !== null);
          const line = planned.find((each) => each.account_id === account);
          const shown = line ? [line] : planned;
          const rows = plan.months.map((month, i) => ({
            month,
            planned: shown.reduce((sum, each) => sum + (each.months[i]!.planned_minor ?? 0), 0),
            spent: shown.reduce((sum, each) => sum + each.months[i]!.spent_minor, 0),
            byHand: !!line?.months[i]!.by_hand,
          }));
          return (
            <Section
              title={t("Month by month")}
              action={
                line &&
                may("finance.budget.manage") && (
                  <Button onClick={() => show({ name: "edit", plan, line })}>
                    {t("Change the months")}
                  </Button>
                )
              }
            >
              {planned.length === 0 ? (
                <Panel>
                  <Empty>
                    {t("Enter a budget for the year first. It is then split over the months.")}
                  </Empty>
                </Panel>
              ) : (
                <>
                  <p className="mb-4 text-muted-foreground">
                    {t(
                      "The budget of the year is split evenly. To plan more for one month, choose an account and change its months.",
                    )}
                  </p>
                  <div className="mb-4 max-w-sm">
                    <Field label={t("Account")}>
                      {(props) => (
                        <select
                          value={line ? account : everything}
                          onChange={(event) => setAccount(event.target.value)}
                          {...props}
                        >
                          <option value={everything}>{t("All accounts with a budget")}</option>
                          {planned.map((each) => (
                            <option key={each.account_id} value={each.account_id}>
                              {each.code} {accountName(each.name)}
                            </option>
                          ))}
                        </select>
                      )}
                    </Field>
                  </div>
                  <Panel>
                    <table className="table">
                      <thead>
                        <tr>
                          <th scope="col">{t("Month")}</th>
                          <th scope="col" className="amount">
                            {t("Planned")}
                          </th>
                          <th scope="col" className="amount">
                            {t("Spent")}
                          </th>
                          <th scope="col" className="amount">
                            {t("Left")}
                          </th>
                        </tr>
                      </thead>
                      <tbody>
                        {rows.map((row) => (
                          <tr key={row.month}>
                            <td>
                              {formatMonth(row.month)}{" "}
                              {row.byHand && <Badge>{t("Set by hand")}</Badge>}{" "}
                              {row.spent > row.planned && row.month <= today() && (
                                <Badge attention>{t("Over the plan")}</Badge>
                              )}
                            </td>
                            <td data-label={t("Planned")} className="amount">
                              {money(row.planned)}
                            </td>
                            <td data-label={t("Spent")} className="amount">
                              {money(row.spent)}
                            </td>
                            <td data-label={t("Left")} className="amount font-semibold">
                              {money(row.planned - row.spent)}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </Panel>
                </>
              )}
            </Section>
          );
        }}
      </Loaded>
      {open && (
        <EditMonths book={book} plan={open.plan} line={open.line} onClose={close} onDone={finish} />
      )}
    </div>
  );
}

function EditMonths({
  book,
  plan,
  line,
  onClose,
  onDone,
}: {
  book: Book;
  plan: MonthlyBudget;
  line: Line;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={t("Months of {name}", { name: accountName(line.name) })}
      schema={z.object({ months: z.array(optionalMoney(book.currency)) })}
      defaults={{
        months: line.months.map((month) =>
          month.by_hand ? typedMoney(month.planned_minor ?? 0, book.currency) : "",
        ),
      }}
      save={t("Save months")}
      onClose={onClose}
      onSave={async ({ months }) => {
        await call(
          api.PUT("/books/{bookId}/budget-months", {
            params: { path: { bookId: book.id } },
            body: {
              year_id: plan.year_id,
              account_id: line.account_id,
              months: plan.months.map((month, i) => ({ month, amount_minor: months[i] ?? null })),
            },
          }),
        );
        await onDone(t("The months of {name} were saved.", { name: accountName(line.name) }));
      }}
    >
      {(form) => (
        <>
          <p>
            {t(
              "The budget for {year} is {budget_minor}. Months that you leave empty share what is left of it.",
              { year: plan.year, budget_minor: formatMoney(line.budget_minor ?? 0, book.currency) },
            )}
          </p>
          <div className="grid gap-4 sm:grid-cols-2">
            {plan.months.map((month, i) => (
              <Input
                key={month}
                form={form}
                name={`months.${i}`}
                inputMode="decimal"
                label={formatMonth(month)}
                hint={t("Now {planned_minor}", {
                  planned_minor: formatMoney(line.months[i]!.planned_minor ?? 0, book.currency),
                })}
              />
            ))}
          </div>
        </>
      )}
    </FormDialog>
  );
}
