"use client";

import { useMutation } from "@tanstack/react-query";
import { useState } from "react";

import { Button, Dialog, DialogActions, Field, FormError } from "@/components/ui";
import { errorMessage } from "@/lib/api/client";
import { t } from "@/lib/language";

const accepted = ["application/pdf", "image/jpeg", "image/png"];

/** Sends one document. `onSend` gets it as the form that the API expects, and reports success itself. */
export function FileDialog({
  title,
  save,
  onSend,
  onClose,
}: {
  title: string;
  save: string;
  onSend: (form: FormData) => Promise<unknown>;
  onClose: () => void;
}) {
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
          else if (!accepted.includes(file.type)) setProblem(t("Choose a PDF, JPEG or PNG file."));
          else if (file.size > 10 * 1024 * 1024) setProblem(t("Choose a file of at most 10 MB."));
          else upload.mutate(file);
        }}
      >
        <FormError message={upload.error ? errorMessage(upload.error) : undefined} />
        <Field label={t("File")} hint={t("PDF, JPEG or PNG, up to 10 MB.")} error={problem}>
          {(props) => (
            <input
              type="file"
              accept={accepted.join(",")}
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
