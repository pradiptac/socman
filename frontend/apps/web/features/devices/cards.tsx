"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, Input, Select } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { atTime } from "@/features/gate/words";
import { choices, codesOf } from "@/features/property/words";
import { PersonField, type Person } from "@/features/residents/person-search";
import { unitChoices } from "@/features/residents/use-my-record";
import { api, call, type AccessCard } from "@/lib/api/client";
import { chosen } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { blockReasons, cardStatus } from "./words";

/** All cards, for the office and the security supervisor. */
export function AccessCards() {
  const { can, may, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<
    { name: "issue" } | { name: "block"; card: AccessCard }
  >();
  const cards = usePages(["access-cards", societyId], (cursor) =>
    call(
      api.GET("/societies/{societyId}/access-cards", {
        params: { path: { societyId }, query: { cursor } },
      }),
    ),
  );
  return (
    <>
      <PageHeader
        title={t("Gate cards")}
        intro={t(
          "Cards with which residents open the gates themselves. A card stops working when its holder moves out.",
        )}
        action={
          may("security.card.manage") && (
            <Button variant="primary" onClick={() => show({ name: "issue" })}>
              {t("Give out a card")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={cards}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("No card has been given out.")}</Empty>
            ) : (
              <CardTable
                rows={rows}
                units={can("property.unit.view") ? "links" : "names"}
                onBlock={(card) => show({ name: "block", card })}
              />
            )}
            <LoadMore query={cards} words={t("Show earlier cards")} />
          </Panel>
        )}
      </Loaded>
      {open?.name === "issue" && <IssueCard onClose={close} onDone={finish} />}
      {open?.name === "block" && <BlockCard card={open.card} onClose={close} onDone={finish} />}
    </>
  );
}

/** The cards of the household of a unit, which can block a lost one itself. */
export function UnitCards({ unitId }: { unitId: string }) {
  const { open, done, show, close, finish } = useDialogs<{ name: "block"; card: AccessCard }>();
  const cards = useQuery({
    queryKey: ["unit-cards", unitId],
    queryFn: async () =>
      (await call(api.GET("/units/{unitId}/access-cards", { params: { path: { unitId } } }))).data,
  });
  return (
    <Section title={t("Gate cards")}>
      <Done message={done} />
      <Loaded query={cards}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("Nobody here has a card for the gates. The office gives them out.")}</Empty>
            ) : (
              <CardTable rows={rows} onBlock={(card) => show({ name: "block", card })} />
            )}
          </Panel>
        )}
      </Loaded>
      {open && <BlockCard card={open.card} onClose={close} onDone={finish} />}
    </Section>
  );
}

function CardTable({
  rows,
  units,
  onBlock,
}: {
  rows: AccessCard[];
  /** Left out where the unit is known. */
  units?: "links" | "names";
  onBlock: (card: AccessCard) => void;
}) {
  const { may } = useCurrent();
  return (
    <table className="table">
      <thead>
        <tr>
          <th scope="col">{t("Holder")}</th>
          {units && <th scope="col">{t("Unit")}</th>}
          <th scope="col">{t("Number ends in")}</th>
          <th scope="col">{t("Last used")}</th>
          <th scope="col">{t("State")}</th>
          <th scope="col">
            <span className="sr-only">{t("Actions")}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        {rows.map((card) => (
          <tr key={card.id}>
            <td>
              <span className="font-semibold">{card.holder_name}</span>
              <p className="text-sm text-muted-foreground">
                {t("Given out {issued_at}", { issued_at: formatDate(card.issued_at) })}
              </p>
            </td>
            {units && (
              <td data-label={t("Unit")}>
                {units === "links" ? (
                  <Link href={`/units/${card.unit_id}`} className="link">
                    {card.unit_code}
                  </Link>
                ) : (
                  card.unit_code
                )}
              </td>
            )}
            <td data-label={t("Number ends in")}>{card.ending}</td>
            <td data-label={t("Last used")}>
              {card.last_used_at ? atTime(card.last_used_at) : t("Never")}
            </td>
            <td data-label={t("State")}>
              <Badge>{cardStatus[card.status]}</Badge>
            </td>
            <td className="sm:text-right">
              {card.status !== "blocked" && may("security.card.block") && (
                <Button variant="quiet" onClick={() => onBlock(card)}>
                  {t("Block")}
                  <span className="sr-only">
                    {" "}
                    {t("the card of {holder_name}", { holder_name: card.holder_name })}
                  </span>
                </Button>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

const block = z.object({ reason: z.enum(codesOf(blockReasons)) });

function BlockCard({
  card,
  onClose,
  onDone,
}: {
  card: AccessCard;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={t("Block the card of {holder_name}?", { holder_name: card.holder_name })}
      schema={block}
      defaults={{ reason: "lost" }}
      save={t("Block card")}
      tone="danger"
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/access-cards/{cardId}/block", {
            params: { path: { cardId: card.id } },
            body,
          }),
        );
        await onDone(
          t("The card of {holder_name} opens nothing any more.", { holder_name: card.holder_name }),
        );
      }}
    >
      {(form) => (
        <>
          <p>
            {t(
              "The card that ends in {ending} stops working at once and for good. If it is found, the office gives it out again.",
              { ending: card.ending },
            )}
          </p>
          <Select form={form} name="reason" label={t("Why")} options={choices(blockReasons)} />
        </>
      )}
    </FormDialog>
  );
}

const newCard = z.object({
  resident_id: chosen(say("Choose a person.")),
  unit_id: chosen(say("Choose a unit.")),
  number: z.string().trim().min(4, say("Enter the whole number of the card.")),
});

function IssueCard({
  onClose,
  onDone,
}: {
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const [person, setPerson] = useState<Person | null>(null);
  const record = useQuery({
    queryKey: ["resident", person?.id],
    queryFn: async () =>
      (
        await call(
          api.GET("/residents/{residentId}", { params: { path: { residentId: person!.id } } }),
        )
      ).data,
    enabled: person !== null,
  });
  return (
    <FormDialog
      title={t("Give out a card")}
      schema={newCard}
      defaults={{ resident_id: "", unit_id: "", number: "" }}
      save={t("Give out card")}
      onClose={onClose}
      onSave={async ({ unit_id, ...body }) => {
        await call(
          api.POST("/units/{unitId}/access-cards", { params: { path: { unitId: unit_id } }, body }),
        );
        await onDone(t("{name} can use the card now.", { name: person!.name }));
      }}
    >
      {(form) => (
        <>
          <PersonField
            label={t("Who gets it")}
            error={form.formState.errors.resident_id?.message}
            value={person}
            onChange={(next) => {
              setPerson(next);
              form.setValue("unit_id", "");
              form.setValue("resident_id", next?.id ?? "", {
                shouldValidate: form.formState.isSubmitted,
              });
            }}
          />
          {person && (
            <Select
              form={form}
              name="unit_id"
              label={t("Unit")}
              empty={t("Choose a unit")}
              options={unitChoices(record.data?.units ?? [])}
            />
          )}
          <Input
            form={form}
            name="number"
            autoCapitalize="characters"
            label={t("Number of the card")}
            hint={t("As printed on it. Only its end is kept in readable form.")}
          />
        </>
      )}
    </FormDialog>
  );
}
