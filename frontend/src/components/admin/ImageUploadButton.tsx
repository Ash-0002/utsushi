'use client';

import { useId, useRef, useState } from 'react';
import { signProductImage } from '@/lib/admin-api';
import { prepareProductImage, putToSignedUrl } from '@/lib/upload';

export interface UploadedImage {
  url: string;
  width: number | null;
  height: number | null;
}

/**
 * Pick a photo, shrink it in the browser, upload it straight to R2, and hand
 * the public URL back. The Go API only signs the upload; it never sees the
 * bytes.
 */
export function ImageUploadButton({
  onUploaded,
  label = 'Upload photo',
  purpose,
  remindToSave = 'Remember to save the product.',
}: {
  onUploaded: (image: UploadedImage) => void;
  label?: string;
  purpose?: 'social';
  remindToSave?: string;
}) {
  const inputId = useId();
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [progress, setProgress] = useState(0);
  const [message, setMessage] = useState<{ tone: 'ok' | 'error'; text: string } | null>(null);

  async function onPick(file: File | undefined) {
    if (!file) return;
    setMessage(null);
    setBusy(true);
    setProgress(0);

    try {
      const prepared = await prepareProductImage(file);

      const signed = await signProductImage({
        filename: prepared.filename,
        contentType: prepared.blob.type || file.type,
        sizeBytes: prepared.blob.size,
        ...(purpose ? { purpose } : {}),
      });
      if (!signed.ok) {
        const detail = signed.error.fields ? Object.values(signed.error.fields)[0] : null;
        setMessage({ tone: 'error', text: detail ?? signed.error.message });
        return;
      }
      if (!signed.data.publicUrl) {
        setMessage({ tone: 'error', text: 'The server did not return a public address for this image.' });
        return;
      }

      const put = await putToSignedUrl(signed.data, prepared.blob, setProgress);
      if (!put.ok) {
        setMessage({ tone: 'error', text: put.message });
        return;
      }

      onUploaded({ url: signed.data.publicUrl, width: prepared.width, height: prepared.height });
      const kb = Math.max(1, Math.round(prepared.blob.size / 1024));
      setMessage({ tone: 'ok', text: `Uploaded (${kb} KB). ${remindToSave}` });
    } finally {
      setBusy(false);
      if (input.current) input.current.value = '';
    }
  }

  return (
    <div className="flex flex-wrap items-center gap-3">
      <label
        htmlFor={inputId}
        className="inline-flex h-9 cursor-pointer items-center rounded border border-line-2 px-3 font-mono text-xs uppercase tracking-[0.1em] text-bone hover:border-accent"
      >
        {busy ? `Uploading ${Math.round(progress * 100)}%` : label}
      </label>
      <input
        ref={input}
        id={inputId}
        type="file"
        accept="image/jpeg,image/png,image/webp"
        className="sr-only"
        disabled={busy}
        onChange={(e) => void onPick(e.target.files?.[0])}
      />
      {message ? (
        <span
          role={message.tone === 'error' ? 'alert' : 'status'}
          className={`font-mono text-xs ${message.tone === 'error' ? 'text-second' : 'text-dim'}`}
        >
          {message.text}
        </span>
      ) : null}
    </div>
  );
}
