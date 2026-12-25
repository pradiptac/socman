"use client";

import { useRef, useState } from "react";
import { z } from "zod";

import { SearchField } from "@/components/search-field";
import { FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Notice } from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { unitChoices, useMyRecord } from "@/features/residents/use-my-record";
import { api, ApiError, call, errorMessage, type UnitListItem } from "@/lib/api/client";
import { chosen, optionalText, text } from "@/lib/forms";
import { maintains } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { useOpenNew } from "@/lib/use-open-new";

import { AssetField, type ChosenAsset } from "./asset-field";
import { photoHint, PhotoField, photoProblem, sendPhoto } from "./photos";
import { categoryChoices, useCategories } from "./settings-data";
import { howBad, linesOf } from "./words";

const shared = "shared";
const newTicket = z
  .object({
    category_id: chosen("Choose what it is about."),
    priority: z.enum(codesOf(howBad)),
    title: text(120),
    description: text(5000),
    /** A home, or "shared" for a place that belongs to everyone. */
    where: chosen("Choose where it is."),
    place: optionalText(120),
    contact: optionalText(120),
    checklist: z.string().transform(linesOf),
  })
  .refine((values) => values.where !== shared || values.place, {
    path: ["place"],
    message: "Say where it is.",
  });

/** Asks for a repair. Staff can also name the equipment and what has to be checked. */
export function NewTicket({
  asset: given,
  onClose,
}: {
  asset?: ChosenAsset & { category_id: string };
  onClose: () => void;
}) {
  const { can, societyId } = useCurrent();
  const openNew = useOpenNew();
  const categories = useCategories();
  const mine = useMyRecord();
  const staff = maintains(can);
  const [asset, setAsset] = useState<ChosenAsset | null>(given ?? null);
  const [unit, setUnit] = useState<UnitListItem | null>(null);
  const [files, setFiles] = useState<File[]>([]);
  const sent = useRef(new Set<File>());

  // The first choice depends on both, so the form waits for them.
  if (!categories.data || (can("resident.self.view") && !mine.data)) return null;
  const homes = unitChoices(mine.data?.units ?? []);
  const kinds = categoryChoices(categories.data);
  return (
    <FormDialog
      title={given ? `Report a problem with ${given.name}` : "Ask for a repair"}
      schema={newTicket}
      defaults={{
        category_id: given?.category_id ?? "",
        priority: "normal",
        title: "",
        description: "",
        where: homes.length === 0 ? shared : homes.length === 1 && !staff ? homes[0]![0] : "",
        place: given?.place ?? "",
        contact: "",
        checklist: "",
      }}
      save="Send request"
      onClose={onClose}
      onSave={async ({ where, ...values }, key) => {
        const wrong = photoProblem(files);
        if (wrong) throw new ApiError(0, "PHOTOS", wrong);
        const { data } = await call(
          api.POST("/societies/{societyId}/tickets", {
            params: { path: { societyId }, header: { "Idempotency-Key": key } },
            body: {
              ...values,
              unit_id: where === shared ? (unit?.id ?? null) : where,
              asset_id: asset?.id ?? null,
            },
          }),
        );
        try {
          for (const file of files) {
            if (sent.current.has(file)) continue;
            await sendPhoto(data.id, file);
            sent.current.add(file);
          }
        } catch (error) {
          // Sending again adds only the photos that are missing: the key makes the request the same one.
          throw new ApiError(
            0,
            "PHOTOS",
            `Your request was sent, but not every photo. ${errorMessage(error)} Send again to add the rest, or close this window.`,
          );
        }
        openNew(`/maintenance/${data.id}`);
      }}
    >
      {(form) => {
        const where = form.watch("where");
        return (
          <>
            {kinds.length === 0 && (
              <Notice tone="warning">
                The office has not set up any kinds of requests yet. Please contact it directly.
              </Notice>
            )}
            <Select
              form={form}
              name="category_id"
              label="What it is about"
              empty="Choose one"
              options={kinds}
            />
            <Input
              form={form}
              name="title"
              label="In a few words"
              hint="Such as: Tap in the kitchen drips."
            />
            <TextArea
              form={form}
              name="description"
              label="What is wrong"
              hint="Since when, and what you have tried."
              rows={4}
            />
            <Select form={form} name="priority" label="How bad it is" options={choices(howBad)} />
            {form.watch("priority") === "emergency" && (
              <Notice tone="warning">
                If someone is in danger, phone for help first. It can take a while until someone
                reads this.
              </Notice>
            )}
            {homes.length > 0 && (
              <Select
                form={form}
                name="where"
                label="Where it is"
                empty="Choose a place"
                options={[...homes, [shared, "Somewhere else in the society"]]}
              />
            )}
            {staff && where === shared && can("property.unit.view") && (
              <SearchField
                label="Home (optional)"
                hint="The household then sees the request and confirms that it is solved."
                placeholder="Unit number or owner"
                list="Units found"
                another="Choose another unit"
                queryKey={["unit-search", societyId]}
                search={async (search) =>
                  (
                    await call(
                      api.GET("/societies/{societyId}/units", {
                        params: { path: { societyId }, query: { search } },
                      }),
                    )
                  ).data
                }
                describe={(found) => [found.code, found.building_name]}
                value={unit}
                onChange={setUnit}
              />
            )}
            <Input
              form={form}
              name="place"
              label={where === shared ? "Which place" : "Which room (optional)"}
              hint={where === shared ? "Such as: Stairs of Aster, second floor." : undefined}
            />
            {staff && can("maintenance.asset.view") && (
              <AssetField value={asset} onChange={setAsset} />
            )}
            <Input
              form={form}
              name="contact"
              label="When and how to reach you (optional)"
              hint="Such as: After 6 in the evening, 98450 00000. Only the team sees it, until the request is closed."
            />
            {staff && (
              <TextArea
                form={form}
                name="checklist"
                label="What has to be checked (optional)"
                hint="One step on each line."
                rows={3}
              />
            )}
            <PhotoField
              label="Photos (optional)"
              hint={`Up to 5. ${photoHint}`}
              error={photoProblem(files)}
              onChange={setFiles}
            />
          </>
        );
      }}
    </FormDialog>
  );
}
