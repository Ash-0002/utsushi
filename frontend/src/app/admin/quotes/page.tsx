/**
 * /admin/quotes — the custom-print inbox.
 *
 * Not in the build list for this panel, but the sidebar links here and a dead
 * nav item is worse than a plain screen. Status, price and note are edited in
 * place with PATCH /admin/quotes/:id; the model file is only ever reached
 * through the presigned URL the detail read returns.
 */

'use client';

import { useCallback, useEffect, useState } from 'react';
import { Button, Input, Select } from '@/components/ui';
import { formatPaise } from '@/lib/money';
import { getQuote, listQuotes, updateQuote } from '@/lib/admin-api';
import {
  EmptyPanel,
  ErrorPanel,
  FilterBar,
  LoadingRows,
  Notice,
  PageHeader,
  Pager,
  Panel,
  PaiseField,
  QuoteStatusPill,
  Textarea,
  formatWhen,
  paiseToRupeeInput,
  rupeesToPaise,
} from '@/components/admin';
import type { AdminQuote, QuoteStatus } from '@/types/admin';
import type { ApiErrorBody, PageMeta } from '@/types';

const LIMIT = 20;

const QUOTE_STATUSES: readonly QuoteStatus[] = [
  'new',
  'quoted',
  'accepted',
  'declined',
  'expired',
];

const STATUS_OPTIONS = [
  { value: '', label: 'Any status' },
  ...QUOTE_STATUSES.map((s) => ({ value: s, label: s })),
];

interface Draft {
  status: QuoteStatus;
  priceRupees: string;
  adminNote: string;
}

export default function AdminQuotesPage() {
  const [status, setStatus] = useState<QuoteStatus | ''>('');
  const [page, setPage] = useState(1);
  const [rows, setRows] = useState<AdminQuote[] | null>(null);
  const [meta, setMeta] = useState<PageMeta | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);

  const [drafts, setDrafts] = useState<Record<string, Draft>>({});
  const [busyId, setBusyId] = useState<string | null>(null);
  const [rowError, setRowError] = useState<{ id: string; error: ApiErrorBody } | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [fileLinks, setFileLinks] = useState<Record<string, { file?: string; photos: string[] }>>({});

  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  useEffect(() => {
    setPage(1);
  }, [status]);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    void (async () => {
      const result = await listQuotes({ status, page, limit: LIMIT });
      if (cancelled) return;
      setLoading(false);
      if (result.ok) {
        setRows(result.data);
        setMeta(result.meta ?? null);
        setDrafts(
          Object.fromEntries(
            result.data.map((quote) => [
              quote.id,
              {
                status: quote.status,
                priceRupees: paiseToRupeeInput(quote.quotedPricePaise ?? null),
                adminNote: quote.adminNote ?? '',
              },
            ]),
          ),
        );
      } else {
        setRows(null);
        setError(result.error);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [status, page, attempt]);

  function patchDraft(id: string, patch: Partial<Draft>) {
    setDrafts((prev) => {
      const current = prev[id];
      if (!current) return prev;
      return { ...prev, [id]: { ...current, ...patch } };
    });
  }

  async function save(quote: AdminQuote) {
    const draft = drafts[quote.id];
    if (!draft) return;
    const paise = draft.priceRupees.trim() === '' ? null : rupeesToPaise(draft.priceRupees);
    if (draft.priceRupees.trim() !== '' && paise === null) {
      setRowError({
        id: quote.id,
        error: { code: 'VALIDATION_FAILED', message: 'A price in rupees, or leave it blank.' },
      });
      return;
    }
    setBusyId(quote.id);
    setRowError(null);
    setNotice(null);
    // Rupees typed above become integer paise here, at the form boundary.
    const result = await updateQuote(quote.id, {
      status: draft.status,
      quotedPricePaise: paise,
      adminNote: draft.adminNote.trim(),
    });
    setBusyId(null);
    if (result.ok) {
      setRows((prev) => (prev ?? []).map((row) => (row.id === quote.id ? result.data : row)));
      setNotice(`Saved ${quote.reference}.`);
      return;
    }
    setRowError({ id: quote.id, error: result.error });
  }

  /** The file URL is presigned and expires; fetch it only when asked for. */
  async function revealFile(quote: AdminQuote) {
    setBusyId(quote.id);
    setRowError(null);
    const result = await getQuote(quote.id);
    setBusyId(null);
    if (result.ok) {
      const photos = result.data.referenceImageUrls ?? [];
      if (result.data.fileUrl || photos.length > 0) {
        setFileLinks((prev) => ({
          ...prev,
          [quote.id]: { file: result.data.fileUrl ?? undefined, photos },
        }));
      } else {
        setRowError({
          id: quote.id,
          error: { code: 'NOT_FOUND', message: 'No files could be linked. Check that image storage is set up.' },
        });
      }
      return;
    }
    setRowError({ id: quote.id, error: result.error });
  }

  return (
    <>
      <PageHeader title="Quotes" subtitle="Custom print requests, newest first." />

      {notice ? (
        <div className="mb-4">
          <Notice tone="ok">{notice}</Notice>
        </div>
      ) : null}

      <FilterBar
        active={status !== ''}
        onReset={() => {
          setStatus('');
          setPage(1);
        }}
        className="sm:max-w-xs"
      >
        <Select
          id="quote-status"
          label="Status"
          value={status}
          options={STATUS_OPTIONS}
          onChange={(e) => setStatus(e.target.value as QuoteStatus | '')}
        />
      </FilterBar>

      {loading && rows === null ? (
        <LoadingRows rows={4} />
      ) : error ? (
        <ErrorPanel error={error} what="load quotes" onRetry={retry} />
      ) : !rows || rows.length === 0 ? (
        <EmptyPanel
          title={status ? 'No quotes match' : 'No quote requests yet'}
          body="The /custom form on the storefront feeds this inbox."
        />
      ) : (
        <>
          <ul className="flex flex-col gap-3">
            {rows.map((quote) => {
              const draft = drafts[quote.id] ?? {
                status: quote.status,
                priceRupees: '',
                adminNote: '',
              };
              const failed = rowError?.id === quote.id ? rowError.error : null;
              const link = fileLinks[quote.id];
              return (
                <li key={quote.id}>
                  <Panel>
                    <div className="flex flex-wrap items-center gap-3">
                      <span className="font-mono text-sm font-bold text-accent">
                        {quote.reference}
                      </span>
                      <QuoteStatusPill status={quote.status} />
                      <span className="text-sm text-bone">{quote.name}</span>
                      <a
                        href={`tel:${quote.phone}`}
                        className="font-mono text-xs text-muted underline-offset-4 hover:text-accent hover:underline"
                      >
                        {quote.phone}
                      </a>
                      <span className="font-mono text-2xs uppercase text-dim">
                        {quote.material} · {quote.finish} · ×{quote.quantity}
                      </span>
                      <span className="font-mono text-2xs uppercase text-dim">
                        {formatWhen(quote.createdAt)}
                      </span>
                    </div>

                    {quote.description ? (
                      <p className="mt-3 whitespace-pre-line text-sm text-muted">
                        {quote.description}
                      </p>
                    ) : null}

                    {quote.fileName || (quote.referenceImageCount ?? 0) > 0 ? (
                      <div className="mt-3 flex flex-wrap items-center gap-3">
                        {quote.fileName ? (
                          <span className="font-mono text-xs text-bone">{quote.fileName}</span>
                        ) : null}
                        {(quote.referenceImageCount ?? 0) > 0 ? (
                          <span className="font-mono text-xs text-dim">
                            {quote.referenceImageCount}{' '}
                            {quote.referenceImageCount === 1 ? 'photo' : 'photos'}
                          </span>
                        ) : null}
                        {link ? (
                          <>
                            {link.file ? (
                              <a
                                href={link.file}
                                className="font-mono text-xs text-accent underline"
                                rel="noreferrer"
                                target="_blank"
                              >
                                Open model (expires in 15 min)
                              </a>
                            ) : null}
                            {link.photos.map((url, i) => (
                              <a
                                key={url}
                                href={url}
                                className="font-mono text-xs text-accent underline"
                                rel="noreferrer"
                                target="_blank"
                              >
                                Photo {i + 1}
                              </a>
                            ))}
                          </>
                        ) : (
                          <Button
                            variant="quiet"
                            disabled={busyId === quote.id}
                            onClick={() => void revealFile(quote)}
                          >
                            Get download links
                          </Button>
                        )}
                      </div>
                    ) : null}

                    <div className="mt-4 grid gap-3 sm:grid-cols-3">
                      <Select
                        id={`quote-status-${quote.id}`}
                        label="Set status"
                        value={draft.status}
                        options={QUOTE_STATUSES.map((s) => ({ value: s, label: s }))}
                        onChange={(e) =>
                          patchDraft(quote.id, { status: e.target.value as QuoteStatus })
                        }
                      />
                      <PaiseField
                        id={`quote-price-${quote.id}`}
                        label="Quoted price"
                        placeholder="blank until quoted"
                        value={draft.priceRupees}
                        onChange={(next) => patchDraft(quote.id, { priceRupees: next })}
                      />
                      <Input
                        id={`quote-current-${quote.id}`}
                        label="Currently quoted"
                        readOnly
                        value={
                          quote.quotedPricePaise === null || quote.quotedPricePaise === undefined
                            ? '—'
                            : formatPaise(quote.quotedPricePaise)
                        }
                      />
                    </div>

                    <div className="mt-3">
                      <Textarea
                        id={`quote-note-${quote.id}`}
                        label="Admin note"
                        rows={2}
                        value={draft.adminNote}
                        onChange={(e) => patchDraft(quote.id, { adminNote: e.target.value })}
                      />
                    </div>

                    <div className="mt-3 flex items-center gap-2">
                      <Button
                        variant="ghost"
                        disabled={busyId === quote.id}
                        onClick={() => void save(quote)}
                      >
                        {busyId === quote.id ? 'Saving…' : 'Save quote'}
                      </Button>
                    </div>

                    {failed ? (
                      <div className="mt-3">
                        <Notice tone="bad">{failed.message}</Notice>
                      </div>
                    ) : null}
                  </Panel>
                </li>
              );
            })}
          </ul>

          <Pager
            page={meta?.page ?? page}
            totalPages={meta?.totalPages ?? 1}
            total={meta?.total}
            busy={loading}
            onPage={setPage}
          />
        </>
      )}
    </>
  );
}
