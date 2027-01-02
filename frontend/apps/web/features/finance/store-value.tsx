"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";

import { ActionDialog } from "@/components/forms";
import { Button, Facts, Loaded, Notice, Panel, Section } from "@/components/ui";
import { api, call, type Book } from "@/lib/api/client";
import { formatMoney, formatMonth } from "@/lib/format";
import { t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";

import { useBooks } from "./data";

/** Whether the value of the store goes into the books each month. See ADR-0079. */
export function StoreValueSection({
  book,
  onDone,
}: {
  book: Book;
  onDone: (message: string) => Promise<unknown>;
}) {
  const { may } = useBooks();
  const { open, show, close } = useDialogs<{ name: "on" | "off" | "enter" }>();
  const params = { path: { bookId: book.id } };
  const query = useQuery({
    queryKey: ["store-value", book.id],
    queryFn: async () => (await call(api.GET("/books/{bookId}/store-value", { params }))).data,
  });
  const turn = (on: boolean) => async () => {
    await call(api.PUT("/books/{bookId}/store-value", { params, body: { on } }));
    close();
    await onDone(
      on
        ? t("The value of the store goes into the books after each month.")
        : t("The value of the store no longer goes into the books."),
    );
  };
  return (
    <Section
      title={t("Store in the accounts")}
      action={
        query.data &&
        may("finance.book.manage") && (
          <Button onClick={() => show({ name: query.data.on ? "off" : "on" })}>
            {query.data.on ? t("Switch off") : t("Switch on")}
          </Button>
        )
      }
    >
      <Loaded query={query}>
        {(store) => {
          const money = (minor: number) => formatMoney(minor, book.currency);
          const month = formatMonth(store.month);
          return (
            <Panel className="space-y-4 p-6">
              <p className="max-w-prose">
                {store.on
                  ? t(
                      "After each month, an entry brings the books to what the parts in the store are worth. Somebody else than the one who switched this on posts it.",
                    )
                  : t(
                      "This is off. What you buy counts as spent, and the books do not show what is still in the store. Ask your accountant before you switch it on.",
                    )}
              </p>
              <Facts
                items={[
                  [t("In the store at the end of {month}", { month }), money(store.value_minor)],
                  [t("In the books on that day"), money(store.book_minor)],
                ]}
              />
              {store.without_price > 0 && (
                <Notice tone="warning">
                  {t("{value} Enter prices under “Spare parts”.", {
                    value:
                      store.without_price === 1
                        ? t("1 part has no price and counts as nothing.")
                        : t("{without_price} parts have no price and count as nothing.", {
                            without_price: store.without_price,
                          }),
                  })}
                </Notice>
              )}
              {store.entry_id ? (
                <p>
                  <Link href={`/entries/${store.entry_id}`} className="link">
                    {t("Open the entry that waits")}
                  </Link>
                </p>
              ) : (
                store.on &&
                store.value_minor !== store.book_minor &&
                may("finance.journal.create") && (
                  <Button onClick={() => show({ name: "enter" })}>{t("Make the entry now")}</Button>
                )
              )}
              {open?.name === "enter" && (
                <ActionDialog
                  title={t("Make the entry for {month}?", { month })}
                  confirm={t("Make the entry")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/books/{bookId}/store-value/entry", { params }));
                    close();
                    await onDone(t("The entry waits until somebody else posts it."));
                  }}
                >
                  <p>
                    {t(
                      "It brings the books from {book_minor} to {value_minor}. It counts once somebody else has posted it.",
                      {
                        book_minor: money(store.book_minor),
                        value_minor: money(store.value_minor),
                      },
                    )}
                  </p>
                </ActionDialog>
              )}
            </Panel>
          );
        }}
      </Loaded>
      {open?.name === "on" && (
        <ActionDialog
          title={t("Put the value of the store into the books?")}
          confirm={t("Switch on")}
          tone="primary"
          onClose={close}
          onSave={turn(true)}
        >
          <p>
            {t(
              "Ask your accountant first. It begins with this month: after its end, an entry for the value of the store waits to be posted. The prices are those under “Spare parts”.",
            )}
          </p>
        </ActionDialog>
      )}
      {open?.name === "off" && (
        <ActionDialog
          title={t("Stop putting the value of the store into the books?")}
          confirm={t("Switch off")}
          onClose={close}
          onSave={turn(false)}
        >
          <p>
            {t(
              "What is in the books stays there. Your accountant can take it out with an entry of their own.",
            )}
          </p>
        </ActionDialog>
      )}
    </Section>
  );
}
