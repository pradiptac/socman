"use client";

import { decodeQR } from "qr/decode.js";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";

import { Button, Dialog, Notice } from "@/components/ui";
import { t } from "@/lib/language";

import { readCode } from "./offline/rules";

export type Code = { code: string } | { token: string };

/**
 * Takes a code from the camera, from someone who types six digits, or from a hand scanner that types what
 * it reads. No gate device is needed.
 */
export function CodeField({
  label,
  hint,
  busy,
  onCode,
  children,
}: {
  label: string;
  hint: string;
  busy: boolean;
  onCode: (code: Code) => void;
  /** What came of the last code. */
  children?: ReactNode;
}) {
  const id = useId();
  const [typed, setTyped] = useState("");
  const [wrong, setWrong] = useState(false);
  const [scanning, setScanning] = useState(false);
  const take = (text: string) => {
    const code = readCode(text);
    setWrong(!code);
    if (!code) return;
    setTyped("");
    onCode(code);
  };
  return (
    <div className="space-y-3">
      <form
        className="flex flex-wrap items-end gap-3"
        onSubmit={(event) => {
          event.preventDefault();
          if (!busy) take(typed);
        }}
      >
        <div className="min-w-0 flex-1 basis-60">
          <label htmlFor={id} className="block text-lg font-semibold">
            {label}
          </label>
          <p id={`${id}-hint`} className="mb-1 text-sm text-muted-foreground">
            {hint}
          </p>
          <input
            id={id}
            className="control min-h-14 text-2xl"
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            inputMode="numeric"
            aria-invalid={wrong}
            aria-describedby={wrong ? `${id}-hint ${id}-error` : `${id}-hint`}
            value={typed}
            onChange={(event) => setTyped(event.target.value)}
          />
        </div>
        <Button type="submit" busy={busy} className="min-h-14 text-lg max-sm:flex-1">
          {t("Check code")}
        </Button>
        <Button
          variant="primary"
          busy={busy}
          className="min-h-14 text-lg max-sm:flex-1"
          onClick={() => setScanning(true)}
        >
          {t("Scan QR code")}
        </Button>
      </form>
      {wrong && (
        <p id={`${id}-error`} role="alert" className="font-medium text-destructive">
          {t("Enter all six digits, or scan the QR code.")}
        </p>
      )}
      {children}
      {scanning && (
        <Scanner
          accepts={(text) => !!readCode(text)}
          otherwise={t("This QR code is not a pass. Ask for the one from the invitation.")}
          byHand={t("enter the six digits")}
          onClose={() => setScanning(false)}
          onRead={(text) => {
            setScanning(false);
            take(text);
          }}
        />
      )}
    </div>
  );
}

const longestSide = 720; // Enough for a code that fills a third of the picture, and quick to search.

/** Reads QR codes with the camera until one is of the right kind. */
export function Scanner({
  accepts,
  otherwise,
  byHand,
  onRead,
  onClose,
}: {
  accepts: (text: string) => boolean;
  /** What to say about any other code. */
  otherwise: string;
  /** What to do where there is no camera. */
  byHand: string;
  onRead: (text: string) => void;
  onClose: () => void;
}) {
  const video = useRef<HTMLVideoElement>(null);
  const [problem, setProblem] = useState<string>();
  const now = useRef({ accepts, otherwise, byHand, onRead });
  useEffect(() => {
    now.current = { accepts, otherwise, byHand, onRead };
  });

  useEffect(() => {
    let stream: MediaStream | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let over = false;
    const canvas = document.createElement("canvas");
    const brush = canvas.getContext("2d", { willReadFrequently: true })!;

    const look = () => {
      const picture = video.current;
      if (over || !picture) return;
      const { videoWidth, videoHeight } = picture;
      if (videoWidth > 0) {
        const scale = Math.min(1, longestSide / Math.max(videoWidth, videoHeight));
        canvas.width = Math.round(videoWidth * scale);
        canvas.height = Math.round(videoHeight * scale);
        brush.drawImage(picture, 0, 0, canvas.width, canvas.height);
        try {
          const text = decodeQR(brush.getImageData(0, 0, canvas.width, canvas.height));
          if (now.current.accepts(text)) return now.current.onRead(text);
          setProblem(now.current.otherwise);
        } catch {
          // No code in this picture.
        }
      }
      timer = setTimeout(look, 150);
    };

    navigator.mediaDevices
      ?.getUserMedia({ video: { facingMode: "environment" } })
      .then(async (camera) => {
        stream = camera;
        if (over || !video.current) return camera.getTracks().forEach((track) => track.stop());
        video.current.srcObject = camera;
        await video.current.play();
        look();
      })
      .catch(() => {
        if (over) return;
        setProblem(
          t("The camera cannot be used. Allow it in the settings of the browser, or {byHand}.", {
            byHand: now.current.byHand,
          }),
        );
      });
    if (!navigator.mediaDevices) now.current.onRead("");
    return () => {
      over = true;
      clearTimeout(timer);
      stream?.getTracks().forEach((track) => track.stop());
    };
  }, []);

  return (
    <Dialog title={t("Scan the QR code")} onClose={onClose}>
      <div className="space-y-4">
        {problem && <Notice tone="warning">{problem}</Notice>}
        <video
          ref={video}
          muted
          playsInline
          aria-label={t("Picture of the camera")}
          className="aspect-square w-full rounded-md bg-foreground object-cover"
        />
        <Button className="min-h-14 w-full text-lg" onClick={onClose}>
          {t("Close the camera")}
        </Button>
      </div>
    </Dialog>
  );
}
