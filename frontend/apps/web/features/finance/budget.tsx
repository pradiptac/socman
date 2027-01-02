"use client";

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, Input } from "@/components/forms";
import { Badge, Button, Field, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, type Book, type Budget } from "@/lib/api/client";
import { optionalMoney } from "@/lib/forms";
import { formatMoney, typedMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";
import { accountName } from "@/lib/standard-names";

import { useBooks, yearOf } from "./data";
import { BudgetByMonth } from "./budget-months";
import { InBook, Sums } from "./frame";

export function BudgetScreen() {
  return <InBook title={t("Budget")}>{(book) => <YearBudget key={book.id} book={book} />}</InBook>;
}

/** What may be spent in a year, beside what was spent and what is ordered but not billed yet. */
function YearBudget({ book }: { book: Book }) {
  const { may } = useBooks();
  const [yearId, setYear] = useState(() => yearOf(book)?.id);
  const { open, done, show, close, finish } = useDialogs<{ name: "edit"; budget: Budget }>();
  const query = useQuery({
    queryKey: ["budget", book.id, yearId],
    enabled: !!yearId,
    queryFn: async () =>
      (
        await call(
          api.GET("/books/{bookId}/budget", {
            params: { path: { bookId: book.id }, query: { year_id: yearId } },
          }),
        )
      ).data,
  });
  const money = (minor: number) => formatMoney(minor, book.currency, false);
  return (
    <>
      <PageHeader
        title={t("Budget")}
        intro={t(
          "What may be spent in a year. A purchase that goes over it gets a warning, and is still possible.",
        )}
        action={
          query.data &&
          may("finance.budget.manage") && (
            <Button variant="primary" onClick={() => show({ name: "edit", budget: query.data })}>
              {t("Change the budget")}
            </Button>
          )
        }
      />
      <Done message={done} />
      {book.years.length > 1 && (
        <div className="mb-6 w-60">
          <Field label={t("Year")}>
            {(props) => (
              <select value={yearId} onChange={(event) => setYear(event.target.value)} {...props}>
                {book.years.map((year) => (
                  <option key={year.id} value={year.id}>
                    {year.name}
                  </option>
                ))}
              </select>
            )}
          </Field>
        </div>
      )}
      <Loaded query={query}>
        {(budget) => {
          const sum = (of: (line: Budget["lines"][number]) => number) =>
            budget.lines.reduce((total, line) => total + of(line), 0);
          return (
            <>
              <Sums
                currency={book.currency}
                items={[
                  [
                    t("Budget for {year}", { year: budget.year }),
                    sum((line) => line.budget_minor ?? 0),
                  ],
                  [t("Spent"), sum((line) => line.spent_minor)],
                  [t("Ordered, not billed yet"), sum((line) => line.promised_minor)],
                ]}
              />
              <Panel>
                <table className="table">
                  <thead>
                    <tr>
                      <th scope="col">{t("Account")}</th>
                      <th scope="col" className="amount">
                        {t("Budget")}
                      </th>
                      <th scope="col" className="amount">
                        {t("Spent")}
                      </th>
                      <th scope="col" className="amount">
                        {t("Ordered")}
                      </th>
                      <th scope="col" className="amount">
                        {t("Left")}
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {budget.lines.map((line) => {
                      const left =
                        line.budget_minor === null
                          ? null
                          : line.budget_minor - line.spent_minor - line.promised_minor;
                      return (
                        <tr key={line.account_id}>
                          <td>
                            {line.code} {accountName(line.name)}{" "}
                            {left !== null && left < 0 && (
                              <Badge attention>{t("Over budget")}</Badge>
                            )}
                          </td>
                          <td data-label={t("Budget")} className="amount">
                            {line.budget_minor === null ? t("None") : money(line.budget_minor)}
                          </td>
                          <td data-label={t("Spent")} className="amount">
                            {money(line.spent_minor)}
                          </td>
                          <td data-label={t("Ordered")} className="amount">
                            {money(line.promised_minor)}
                          </td>
                          <td data-label={t("Left")} className="amount font-semibold">
                            {left === null ? "" : money(left)}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </Panel>
            </>
          );
        }}
      </Loaded>
      {yearId && !!query.data?.lines.length && <BudgetByMonth book={book} yearId={yearId} />}
      {open && <EditBudget book={book} budget={open.budget} onClose={close} onDone={finish} />}
    </>
  );
}

function EditBudget({
  book,
  budget,
  onClose,
  onDone,
}: {
  book: Book;
  budget: Budget;
  onClose: () => void;
  onDone: (message: string) => unknown;
}) {
  return (
    <FormDialog
      title={t("Budget for {year}", { year: budget.year })}
      schema={z.object({
        lines: z.array(
          z.object({ account_id: z.string(), amount_minor: optionalMoney(book.currency) }),
        ),
      })}
      defaults={{
        lines: budget.lines.map((line) => ({
          account_id: line.account_id,
          amount_minor:
            line.budget_minor === null ? "" : typedMoney(line.budget_minor, book.currency),
        })),
      }}
      save={t("Save budget")}
      onClose={onClose}
      onSave={async ({ lines }) => {
        await call(
          api.PUT("/books/{bookId}/budget", {
            params: { path: { bookId: book.id } },
            body: { year_id: budget.year_id, lines },
          }),
        );
        await onDone(t("The budget for {year} was saved.", { year: budget.year }));
      }}
    >
      {(form) => (
        <>
          <p>
            {t("Amounts for the whole year in {currency}. Leave an account empty for no budget.", {
              currency: book.currency,
            })}
          </p>
          {budget.lines.map((line, i) => (
            <Input
              key={line.account_id}
              form={form}
              name={`lines.${i}.amount_minor`}
              inputMode="decimal"
              label={`${line.code} ${accountName(line.name)}`}
            />
          ))}
        </>
      )}
    </FormDialog>
  );
}
