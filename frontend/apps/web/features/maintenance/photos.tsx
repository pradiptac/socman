"use client";

import { Plus } from "lucide-react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { Button, Dialog, DialogActions, Field, FormError, Loaded, Section } from "@/components/ui";
import { api, call, errorMessage, type TicketPhoto } from "@/lib/api/client";
import { t } from "@/lib/language";

const accepted = ["image/jpeg", "image/png"];
const maxBytes = 10 * 1024 * 1024;
export const maxPhotos = 5;

/** What is wrong with the chosen files, or undefined. */
export function photoProblem(files: File[], free = maxPhotos): string | undefined {
  if (files.length > free)
    return t("Choose at most {free} {value}.", {
      free,
      value: free === 1 ? t("photo") : t("photos"),
    });
  if (files.some((file) => !accepted.includes(file.type))) return t("Choose JPEG or PNG photos.");
  if (files.some((file) => file.size > maxBytes)) return t("Choose photos of at most 10 MB each.");
}

export async function sendPhoto(ticketId: string, file: File) {
  const form = new FormData();
  form.append("file", file);
  await call(
    api.POST("/tickets/{ticketId}/photos", {
      params: { path: { ticketId } },
      body: { file: "" }, // The type describes a file as text. The form below is what is sent.
      bodySerializer: () => form,
    }),
  );
}

export function PhotoField({
  label,
  hint,
  error,
  onChange,
}: {
  label: string;
  hint: string;
  error?: string;
  onChange: (files: File[]) => void;
}) {
  return (
    <Field label={label} hint={hint} error={error}>
      {(props) => (
        <input
          type="file"
          multiple
          accept={accepted.join(",")}
          {...props}
          onChange={(event) => onChange([...(event.target.files ?? [])])}
        />
      )}
    </Field>
  );
}

export function Photos({
  ticketId,
  mayAdd,
  own,
}: {
  ticketId: string;
  mayAdd: boolean;
  own: boolean;
}) {
  const client = useQueryClient();
  const key = ["ticket-photos", ticketId];
  const [adding, setAdding] = useState(false);
  const [shown, setShown] = useState<{ photo: TicketPhoto; name: string }>();
  const [failed, setFailed] = useState(false);
  const photos = useQuery({
    queryKey: key,
    queryFn: async () =>
      (await call(api.GET("/tickets/{ticketId}/photos", { params: { path: { ticketId } } }))).data,
    // A link works for a minute, which is enough to load the photo. Reading the list again must not
    // load photos again that are already here, and an old link must not be tried on a later visit.
    staleTime: Infinity,
    gcTime: 0,
    structuralSharing: (before, now) =>
      (now as TicketPhoto[]).map(
        (photo) => (before as TicketPhoto[] | undefined)?.find((p) => p.id === photo.id) ?? photo,
      ),
  });
  const free = maxPhotos - (photos.data?.filter((photo) => photo.by_staff !== own).length ?? 0);
  if (photos.data?.length === 0 && !mayAdd) return null;
  const names = nameAll(photos.data ?? []);
  return (
    <Section
      title={t("Photos")}
      action={
        mayAdd &&
        free > 0 && (
          <Button onClick={() => setAdding(true)}>
            <Plus aria-hidden />
            {t("Add photos")}
          </Button>
        )
      }
    >
      <Loaded query={photos}>
        {(rows) =>
          rows.length === 0 ? (
            <p className="text-muted-foreground">
              {t("A photo often shows faster what is wrong.")}
            </p>
          ) : (
            <>
              <ul className="flex flex-wrap gap-3">
                {rows.map((photo, index) => (
                  <li key={photo.id}>
                    <button
                      type="button"
                      className="block overflow-hidden rounded-md border border-border bg-card hover:border-foreground"
                      onClick={() => setShown({ photo, name: names[index]! })}
                    >
                      {/* The address is private and works for a minute, so no server resizes it on the way. */}
                      {/* eslint-disable-next-line @next/next/no-img-element */}
                      <img
                        src={photo.url}
                        alt={names[index]}
                        className="size-32 object-cover"
                        onError={() => setFailed(true)}
                      />
                    </button>
                    <span className="mt-1 block text-sm text-muted-foreground">
                      {photo.by_staff ? t("From the team") : t("From the request")}
                    </span>
                  </li>
                ))}
              </ul>
              {failed && (
                <p className="mt-2">
                  {t("Some photos did not load.")}{" "}
                  <Button
                    variant="quiet"
                    onClick={() => {
                      setFailed(false);
                      void client.resetQueries({ queryKey: key });
                    }}
                  >
                    {t("Try again")}
                  </Button>
                </p>
              )}
            </>
          )
        }
      </Loaded>
      {shown && (
        <Dialog title={shown.name} onClose={() => setShown(undefined)}>
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={shown.photo.url}
            alt={shown.name}
            className="max-h-[70dvh] w-full object-contain"
          />
          <div className="mt-6 flex justify-end">
            <Button onClick={() => setShown(undefined)}>{t("Close")}</Button>
          </div>
        </Dialog>
      )}
      {adding && (
        <AddPhotos
          ticketId={ticketId}
          free={free}
          onClose={() => setAdding(false)}
          onSent={() => client.invalidateQueries({ queryKey: key })}
        />
      )}
    </Section>
  );
}

/** "Photo 1", and "Photo 1 of the work" for those from the team. */
function nameAll(photos: TicketPhoto[]): string[] {
  return photos.map((photo, index) => {
    const nth = photos.slice(0, index + 1).filter((p) => p.by_staff === photo.by_staff).length;
    return photo.by_staff
      ? t("Photo {nth} of the work", { nth })
      : t("Photo {nth} of the problem", { nth });
  });
}

function AddPhotos({
  ticketId,
  free,
  onClose,
  onSent,
}: {
  ticketId: string;
  free: number;
  onClose: () => void;
  onSent: () => Promise<unknown>;
}) {
  const [files, setFiles] = useState<File[]>([]);
  const [problem, setProblem] = useState<string>();
  const upload = useMutation({
    mutationFn: async () => {
      // One after the other. Those that arrived are not sent again after a failure.
      for (const file of files) {
        await sendPhoto(ticketId, file);
        setFiles((left) => left.filter((other) => other !== file));
      }
    },
    onSuccess: onClose,
    onSettled: onSent,
  });
  return (
    <Dialog title={t("Add photos")} onClose={onClose}>
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (upload.isPending) return;
          const wrong = files.length === 0 ? t("Choose a photo.") : photoProblem(files, free);
          setProblem(wrong);
          if (!wrong) upload.mutate();
        }}
      >
        <FormError message={upload.error ? errorMessage(upload.error) : undefined} />
        <PhotoField
          label={t("Photos")}
          hint={`${photoHint()} ${free === 1 ? t("1 more photo fits.") : t("{free} more photos fit.", { free })}`}
          error={problem}
          onChange={(next) => {
            setProblem(undefined);
            setFiles(next);
          }}
        />
        <DialogActions onCancel={onClose}>
          <Button type="submit" variant="primary" busy={upload.isPending}>
            {t("Add photos")}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}

export const photoHint = () =>
  t(
    "JPEG or PNG. Where a photo was taken is removed. Only the household and those who work on the request see it.",
  );
