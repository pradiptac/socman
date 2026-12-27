"use client";

import { useMutation } from "@tanstack/react-query";

import { Button, FormError } from "@/components/ui";
import { ApiError, errorMessage, type Download } from "@/lib/api/client";

const pause = (ms: number) => new Promise((done) => setTimeout(done, ms));

/** A new file is checked for viruses first, which takes a moment. Then the button simply takes longer. */
export async function onceChecked<T>(read: () => Promise<T>, tries = 8): Promise<T> {
  try {
    return await read();
  } catch (error) {
    if (tries <= 1 || !(error instanceof ApiError) || error.code !== "FILE_WAITING") throw error;
    await pause(1500);
    return onceChecked(read, tries - 1);
  }
}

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
    mutationFn: () => onceChecked(read),
    onSuccess: ({ data }) => window.location.assign(data.url),
  });
  return (
    <>
      <Button variant="quiet" busy={open.isPending} onClick={() => open.mutate()}>
        {words}
        {about && <span className="sr-only"> {about}</span>}
      </Button>
      {open.error && <FormError message={errorMessage(open.error)} />}
    </>
  );
}
