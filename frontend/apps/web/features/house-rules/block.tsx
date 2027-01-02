"use client";

import { useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { ActionDialog, FormDialog, Select, TextArea } from "@/components/forms";
import { reportReasons } from "@/features/market/words";
import { choices, codesOf } from "@/features/property/words";
import { api, call } from "@/lib/api/client";
import { optionalText } from "@/lib/forms";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

/** Blocks whoever wrote something. Exactly one of these is given. */
export function BlockDialog({
  name,
  of,
  onClose,
  onDone,
}: {
  name: string;
  of:
    | { advert_id: string }
    | { talk_id: string }
    | { notice_id: string }
    | { shop_id: string }
    | { shop_order_id: string };
  onClose: () => void;
  onDone: () => unknown;
}) {
  const { societyId } = useCurrent();
  const client = useQueryClient();
  return (
    <ActionDialog
      title={t("Block {name}?", { name })}
      confirm={t("Block")}
      onClose={onClose}
      onSave={async () => {
        await call(
          api.POST("/societies/{societyId}/blocked-people", {
            params: { path: { societyId } },
            body: of,
          }),
        );
        // Lists read before still hold what they wrote.
        await client.invalidateQueries({ refetchType: "none" });
        await onDone();
      }}
    >
      <p>
        {t(
          "You no longer see each other's adverts and cannot write to each other. What they write to a group does not reach you. They are not told.",
        )}
      </p>
      <p>
        {t(
          "Notices from the office still reach you. You find the people you blocked with the house rules.",
        )}
      </p>
    </ActionDialog>
  );
}

const form = z
  .object({ reason: z.enum(codesOf(reportReasons)), words: optionalText(1000) })
  .refine((value) => value.reason !== "other" || value.words, {
    path: ["words"],
    ...say("Write what is wrong."),
  });

/** Asks why something should be looked at by the office. */
export function ReportDialog({
  children,
  onClose,
  onSave,
}: {
  children: React.ReactNode;
  onClose: () => void;
  onSave: (body: z.output<typeof form>) => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={t("What is wrong with it?")}
      schema={form}
      defaults={{ reason: "forbidden", words: "" }}
      save={t("Report it")}
      onClose={onClose}
      onSave={onSave}
    >
      {(fields) => (
        <>
          {children}
          <Select
            form={fields}
            name="reason"
            label={t("Reason")}
            options={choices(reportReasons)}
          />
          <TextArea form={fields} name="words" label={t("In your words (optional)")} rows={3} />
        </>
      )}
    </FormDialog>
  );
}

/** The same for a conversation or a group notice. */
export function ReportPost({
  of,
  children,
  onClose,
  onDone,
}: {
  of: { talk_id: string } | { notice_id: string };
  children: React.ReactNode;
  onClose: () => void;
  onDone: () => unknown;
}) {
  const { societyId } = useCurrent();
  return (
    <ReportDialog
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/societies/{societyId}/reported-posts", {
            params: { path: { societyId } },
            body: { ...of, ...body },
          }),
        );
        await onDone();
      }}
    >
      {children}
    </ReportDialog>
  );
}
