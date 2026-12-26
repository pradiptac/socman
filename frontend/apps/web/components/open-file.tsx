"use client";

import { useMutation } from "@tanstack/react-query";

import { Button, FormError } from "@/components/ui";
import { errorMessage, type Download } from "@/lib/api/client";

/** Fetches a link to a stored file, which works for a few minutes, and follows it. */
export function OpenFile({
  words,
  about,
  read,
}: {
  words: string;
  /** Tells the buttons of a list apart for those who cannot see it. */
  about?: string;
  read: () => Promise<{ data: Download }>;
}) {
  const open = useMutation({
    mutationFn: read,
    onSuccess: ({ data }) => window.location.assign(data.url),
  });
  return (
    <>
      <Button variant="quiet" busy={open.isPending} onClick={() => open.mutate()}>
        {words}
        {about && <span className="sr-only">: {about}</span>}
      </Button>
      {open.error && <FormError message={errorMessage(open.error)} />}
    </>
  );
}
