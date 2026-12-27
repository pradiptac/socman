"use client";

import { useQuery } from "@tanstack/react-query";
import { PawPrint, Plus } from "lucide-react";
import { z } from "zod";

import { FileDialog } from "@/components/file-dialog";
import { ActionDialog, Done, FormDialog, Input, Select, Tick } from "@/components/forms";
import { Picture } from "@/components/picture";
import { Badge, Button, Empty, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { unitChoices, useMyRecord } from "@/features/residents/use-my-record";
import { api, call, type Pet } from "@/lib/api/client";
import { optionalDay, text } from "@/lib/forms";
import { formatDay, today } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

export const petKinds: Record<Pet["kind"], string> = {
  get dog() {
    return t("Dog");
  },
  get cat() {
    return t("Cat");
  },
  get bird() {
    return t("Bird");
  },
  get fish() {
    return t("Fish");
  },
  get other() {
    return t("Another animal");
  },
};

type Open =
  | { name: "add" }
  | { name: "edit"; pet: Pet }
  | { name: "remove"; pet: Pet }
  | { name: "photo"; pet: Pet };

export function Pets() {
  const { can, may, societyId } = useCurrent();
  const pets = useQuery({
    queryKey: ["pets", societyId],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/pets", { params: { path: { societyId } } }))).data
        .items,
  });
  const { open, done, show, close, finish } = useDialogs<Open>();
  const keeps = can("community.pet.manage");
  return (
    <>
      <PageHeader
        title={t("Pets")}
        intro={
          keeps
            ? t(
                "Only your home and the office see your pets, unless you share them with neighbours.",
              )
            : t("The pets of all homes. The office sees when their vaccinations are due.")
        }
        action={
          may("community.pet.manage") && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              {t("Add a pet")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={pets}>
        {(rows) => {
          const mine = rows.filter((pet) => pet.mine);
          const others = rows.filter((pet) => !pet.mine);
          return (
            <div className="space-y-10">
              {keeps && (
                <Section title={t("Pets of your home")}>
                  <Panel>
                    {mine.length === 0 && <Empty>{t("You have not entered a pet yet.")}</Empty>}
                    <PetList
                      pets={mine}
                      actions={
                        may("community.pet.manage")
                          ? (pet) => (
                              <>
                                <Act pet={pet} onClick={() => show({ name: "edit", pet })}>
                                  {t("Edit")}
                                </Act>
                                <Act pet={pet} onClick={() => show({ name: "photo", pet })}>
                                  {pet.has_photo ? t("Another photo") : t("Add a photo")}
                                </Act>
                                <Act pet={pet} onClick={() => show({ name: "remove", pet })}>
                                  {t("Remove")}
                                </Act>
                              </>
                            )
                          : undefined
                      }
                    />
                  </Panel>
                </Section>
              )}
              {(others.length > 0 || !keeps) && (
                <Section title={keeps ? t("Pets of neighbours") : t("All pets")}>
                  <Panel>
                    {others.length === 0 && <Empty>{t("No home has entered a pet yet.")}</Empty>}
                    <PetList pets={others} />
                  </Panel>
                </Section>
              )}
            </div>
          );
        }}
      </Loaded>
      {open?.name === "add" && (
        <PetForm onClose={close} onDone={(name) => finish(t("{name} was added.", { name }))} />
      )}
      {open?.name === "edit" && (
        <PetForm
          pet={open.pet}
          onClose={close}
          onDone={() => finish(t("The changes were saved."))}
        />
      )}
      {open?.name === "photo" && (
        <FileDialog
          title={t("Photo of {name}", { name: open.pet.name })}
          save={t("Add a photo")}
          kind="photo"
          onClose={close}
          onSend={async (form) => {
            await call(
              api.PUT("/pets/{petId}/photo", {
                params: { path: { petId: open.pet.id } },
                body: { file: "" },
                bodySerializer: () => form,
              }),
            );
            await finish(t("The photo was added."));
          }}
        />
      )}
      {open?.name === "remove" && (
        <ActionDialog
          title={t("Remove {name}?", { name: open.pet.name })}
          confirm={t("Remove")}
          onClose={close}
          onSave={async () => {
            await call(api.DELETE("/pets/{petId}", { params: { path: { petId: open.pet.id } } }));
            await finish(t("{name} was removed.", { name: open.pet.name }));
          }}
        >
          <p>{t("Nobody sees this pet any more, and nobody is reminded of its vaccination.")}</p>
        </ActionDialog>
      )}
    </>
  );
}

function Act({
  pet,
  onClick,
  children,
}: {
  pet: Pet;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <Button variant="quiet" onClick={onClick}>
      {children}
      <span className="sr-only"> {pet.name}</span>
    </Button>
  );
}

function PetList({ pets, actions }: { pets: Pet[]; actions?: (pet: Pet) => React.ReactNode }) {
  return (
    <ul className="divide-y divide-border">
      {pets.map((pet) => (
        <li key={pet.id} className="flex gap-4 px-4 py-4 sm:px-6">
          {pet.has_photo ? (
            <Picture
              id={["pet", pet.id, pet.version]}
              alt=""
              read={() =>
                call(api.GET("/pets/{petId}/photo", { params: { path: { petId: pet.id } } }))
              }
              className="size-20 shrink-0 rounded-md"
            />
          ) : (
            <span
              aria-hidden
              className="grid size-20 shrink-0 place-items-center rounded-md bg-primary-soft text-primary"
            >
              <PawPrint className="size-7" />
            </span>
          )}
          <div className="min-w-0 flex-1">
            <p className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <span className="text-lg font-medium break-words">{pet.name}</span>
              {pet.mine && pet.shared && <Badge>{t("Neighbours see it")}</Badge>}
            </p>
            <p>
              {petKinds[pet.kind]}, {pet.unit_code}
            </p>
            {pet.vaccinated_on && (
              <p className="text-sm text-muted-foreground">
                {t("Vaccinated on {day}", { day: formatDay(pet.vaccinated_on) })}
              </p>
            )}
            {pet.vaccination_due && (
              <p className="text-sm text-muted-foreground">
                {pet.vaccination_due < today() ? (
                  <span className="font-medium text-destructive">
                    {t("Vaccination was due on {day}", { day: formatDay(pet.vaccination_due) })}
                  </span>
                ) : (
                  t("Next vaccination on {day}", { day: formatDay(pet.vaccination_due) })
                )}
              </p>
            )}
            {actions && <div className="-ml-3 flex flex-wrap">{actions(pet)}</div>}
          </div>
        </li>
      ))}
    </ul>
  );
}

const petForm = z
  .object({
    unit_id: z.string().min(1, say("Choose a unit.")),
    name: text(60),
    kind: z.enum(codesOf(petKinds)),
    vaccinated_on: optionalDay,
    vaccination_due: optionalDay,
    shared: z.boolean(),
  })
  .refine((pet) => !pet.vaccinated_on || pet.vaccinated_on <= today(), {
    path: ["vaccinated_on"],
    ...say("Choose today or an earlier day."),
  });

function PetForm({
  pet,
  onClose,
  onDone,
}: {
  pet?: Pet;
  onClose: () => void;
  onDone: (name: string) => Promise<unknown>;
}) {
  const mine = useMyRecord();
  // An owner who lets a home does not keep pets in it. The API says so if they choose it.
  const units = unitChoices(mine.data?.units ?? []);
  if (!mine.data) return null;
  return (
    <FormDialog
      title={pet ? t("Edit {name}", { name: pet.name }) : t("Add a pet")}
      schema={petForm}
      defaults={{
        unit_id: pet?.unit_id ?? (units.length === 1 ? units[0]![0] : ""),
        name: pet?.name ?? "",
        kind: pet?.kind ?? "dog",
        vaccinated_on: pet?.vaccinated_on ?? "",
        vaccination_due: pet?.vaccination_due ?? "",
        shared: pet?.shared ?? false,
      }}
      save={pet ? t("Save changes") : t("Add a pet")}
      onClose={onClose}
      onSave={async ({ unit_id, ...body }, key) => {
        await (pet
          ? call(
              api.PATCH("/pets/{petId}", {
                params: { path: { petId: pet.id } },
                body: { ...body, version: pet.version },
              }),
            )
          : call(
              api.POST("/units/{unitId}/pets", {
                params: { path: { unitId: unit_id }, header: { "Idempotency-Key": key } },
                body,
              }),
            ));
        await onDone(body.name);
      }}
    >
      {(form) => (
        <>
          {!pet && units.length !== 1 && (
            <Select
              form={form}
              name="unit_id"
              label={t("In which unit")}
              empty={t("Choose a unit")}
              options={units}
            />
          )}
          <Input form={form} name="name" label={t("Name")} />
          <Select form={form} name="kind" label={t("Kind")} options={choices(petKinds)} />
          <Input
            form={form}
            name="vaccinated_on"
            type="date"
            label={t("Last vaccination (optional)")}
          />
          <Input
            form={form}
            name="vaccination_due"
            type="date"
            label={t("Next vaccination (optional)")}
            hint={t("We remind your home two weeks before.")}
          />
          <Tick
            form={form}
            name="shared"
            label={t("Show it to neighbours")}
            hint={t(
              "They see its name, photo and home, and not the vaccinations. This helps when it is lost.",
            )}
          />
        </>
      )}
    </FormDialog>
  );
}
