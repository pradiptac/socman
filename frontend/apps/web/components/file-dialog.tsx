"use client";

import { useMutation } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";

import { Button, Dialog, DialogActions, Field, FormError } from "@/components/ui";
import { errorMessage } from "@/lib/api/client";
import { t } from "@/lib/language";

const kinds = {
  paper: {
    accept: "application/pdf,image/jpeg,image/png",
    fits: (file: File) => /^(application\/pdf|image\/(jpeg|png))$/.test(file.type),
    megabytes: 10,
    hint: () => t("PDF, JPEG or PNG, up to 10 MB."),
    wrong: () => t("Choose a PDF, JPEG or PNG file."),
    large: () => t("Choose a file of at most 10 MB."),
  },
  photo: {
    accept: "image/jpeg,image/png",
    fits: (file: File) => /^image\/(jpeg|png)$/.test(file.type),
    megabytes: 10,
    hint: () => t("JPEG or PNG, up to 10 MB."),
    wrong: () => t("Choose a JPEG or PNG file."),
    large: () => t("Choose a file of at most 10 MB."),
  },
  // The browser often does not know the type of a table, so its name decides.
  table: {
    accept: ".xlsx,.csv",
    fits: (file: File) => /\.(xlsx|csv)$/i.test(file.name),
    megabytes: 5,
    hint: () => t("Excel (.xlsx) or CSV, up to 5 MB."),
    wrong: () => t("Choose an Excel workbook (.xlsx) or a CSV file."),
    large: () => t("Choose a file of at most 5 MB."),
  },
};

/** Sends one document. `onSend` gets it as the form that the API expects, and reports success itself. */
export function FileDialog({
  title,
  save,
  kind = "paper",
  children,
  onSend,
  onClose,
}: {
  title: string;
  save: string;
  kind?: keyof typeof kinds;
  /** What to know before choosing the file. */
  children?: ReactNode;
  onSend: (form: FormData) => Promise<unknown>;
  onClose: () => void;
}) {
  const { accept, fits, megabytes, hint, wrong, large } = kinds[kind];
  const [file, setFile] = useState<File>();
  const [problem, setProblem] = useState<string>();
  const upload = useMutation({
    mutationFn: (chosen: File) => {
      const form = new FormData();
      form.append("file", chosen);
      return onSend(form);
    },
  });
  return (
    <Dialog title={title} onClose={onClose}>
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (!file) setProblem(t("Choose a file."));
          else if (!fits(file)) setProblem(wrong());
          else if (file.size > megabytes * 1024 * 1024) setProblem(large());
          else upload.mutate(file);
        }}
      >
        {children}
        <FormError message={upload.error ? errorMessage(upload.error) : undefined} />
        <Field label={t("File")} hint={hint()} error={problem}>
          {(props) => (
            <input
              type="file"
              accept={accept}
              {...props}
              onChange={(event) => {
                setProblem(undefined);
                setFile(event.target.files?.[0]);
              }}
            />
          )}
        </Field>
        <DialogActions onCancel={onClose}>
          <Button type="submit" variant="primary" busy={upload.isPending}>
            {save}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}
