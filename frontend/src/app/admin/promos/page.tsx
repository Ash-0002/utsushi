/**
 * /admin/promos — discount codes.
 *
 * A code is either a percentage off (optionally capped) or a flat rupee
 * amount off, judged against the cart total before shipping. The server does
 * all the checking when a customer orders: this screen only sets the rules.
 *
 * What a code is worth (percent or amount) is fixed once it exists. To change
 * the deal, make a new code and switch the old one off, so an order's history
 * always matches the code it used.
 */

'use client';

import { useCallback, useEffect, useState } from 'react';
import { Badge, Button, Input, Select } from '@/components/ui';
import { createPromo, deletePromo, listPromos, updatePromo } from '@/lib/admin-api';
import {
  Checkbox,
  ConfirmButton,
  EmptyPanel,
  ErrorPanel,
  LoadingRows,
  Notice,
  PageHeader,
  PaiseField,
  Panel,
  rupeesToPaise,
} from '@/components/admin';
import { formatPaise } from '@/lib/money';
import type { AdminPromo, PromoKind, PromoWrite } from '@/types/admin';
import type { ApiErrorBody } from '@/types';

/** The shop's calendar, whatever zone the admin's laptop is set to. */
const SHOP_TZ = 'Asia/Kolkata';

function dayOf(iso: string | null | undefined): string {
  if (!iso) return '';
  return new Date(iso).toLocaleDateString('en-CA', { timeZone: SHOP_TZ });
}

/** "2026-12-31" → the last second of that day in India, as an ISO instant. */
function endOfDay(day: string): string | null {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) return null;
  const d = new Date(`${day}T23:59:59+05:30`);
  return Number.isNaN(d.getTime()) ? null : d.toISOString();
}

function startOfDay(day: string): string | null {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) return null;
  const d = new Date(`${day}T00:00:00+05:30`);
  return Number.isNaN(d.getTime()) ? null : d.toISOString();
}

function toInt(value: string): number | null {
  const text = value.trim();
  if (text === '' || !/^\d+$/.test(text)) return null;
  return Number.parseInt(text, 10);
}

function describe(p: AdminPromo): string {
  const deal =
    p.kind === 'percent'
      ? `${p.value}% off${p.maxDiscountPaise ? `, up to ${formatPaise(p.maxDiscountPaise)}` : ''}`
      : `${formatPaise(p.value)} off`;
  const min = p.minSubtotalPaise > 0 ? ` on orders of ${formatPaise(p.minSubtotalPaise)}+` : '';
  return deal + min;
}

function standing(p: AdminPromo): { label: string; tone: 'accent' | 'muted' | 'second' } {
  const now = Date.now();
  if (!p.isActive) return { label: 'Off', tone: 'muted' };
  if (p.maxUses != null && p.usedCount >= p.maxUses) return { label: 'Used up', tone: 'muted' };
  if (p.expiresAt && new Date(p.expiresAt).getTime() <= now) return { label: 'Expired', tone: 'muted' };
  if (p.startsAt && new Date(p.startsAt).getTime() > now) return { label: 'Scheduled', tone: 'second' };
  return { label: 'Live', tone: 'accent' };
}

function messageOf(error: ApiErrorBody): string {
  const first = error.fields ? Object.values(error.fields)[0] : undefined;
  return first ?? error.message;
}

interface NewDraft {
  code: string;
  kind: PromoKind;
  value: string;
  cap: string;
  min: string;
  maxUses: string;
  starts: string;
  ends: string;
  onePerPhone: boolean;
  description: string;
}

const EMPTY: NewDraft = {
  code: '',
  kind: 'percent',
  value: '',
  cap: '',
  min: '',
  maxUses: '',
  starts: '',
  ends: '',
  onePerPhone: true,
  description: '',
};

interface EditDraft {
  maxUses: string;
  ends: string;
  isActive: boolean;
}

function editOf(p: AdminPromo): EditDraft {
  return {
    maxUses: p.maxUses == null ? '' : String(p.maxUses),
    ends: dayOf(p.expiresAt),
    isActive: p.isActive,
  };
}

export default function AdminPromosPage() {
  const [rows, setRows] = useState<AdminPromo[] | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);
  const [notice, setNotice] = useState<string | null>(null);

  const [fresh, setFresh] = useState<NewDraft>(EMPTY);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);

  const [edits, setEdits] = useState<Record<string, EditDraft>>({});
  const [busyId, setBusyId] = useState<string | null>(null);
  const [rowError, setRowError] = useState<{ id: string; message: string } | null>(null);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    void (async () => {
      const result = await listPromos();
      if (cancelled) return;
      setLoading(false);
      if (result.ok) {
        setRows(result.data);
        setEdits(Object.fromEntries(result.data.map((p) => [p.id, editOf(p)])));
      } else {
        setRows(null);
        setError(result.error);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [attempt]);

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setCreateError(null);
    setNotice(null);

    const body: PromoWrite = {
      code: fresh.code.trim().toUpperCase(),
      kind: fresh.kind,
      onePerPhone: fresh.onePerPhone,
      isActive: true,
    };
    if (fresh.description.trim()) body.description = fresh.description.trim();

    if (fresh.kind === 'percent') {
      const pct = toInt(fresh.value);
      if (pct === null) {
        setCreateError('Enter the percentage as a whole number, like 10.');
        return;
      }
      body.value = pct;
      if (fresh.cap.trim() !== '') {
        const cap = rupeesToPaise(fresh.cap);
        if (cap === null || cap <= 0) {
          setCreateError('The cap is a rupee amount above zero, or leave it empty.');
          return;
        }
        body.maxDiscountPaise = cap;
      }
    } else {
      const paise = rupeesToPaise(fresh.value);
      if (paise === null || paise <= 0) {
        setCreateError('Enter the discount in rupees, like 200.');
        return;
      }
      body.value = paise;
    }

    if (fresh.min.trim() !== '') {
      const min = rupeesToPaise(fresh.min);
      if (min === null || min < 0) {
        setCreateError('The minimum order is a rupee amount, or leave it empty.');
        return;
      }
      body.minSubtotalPaise = min;
    }
    if (fresh.maxUses.trim() !== '') {
      const uses = toInt(fresh.maxUses);
      if (uses === null || uses < 1) {
        setCreateError('Total uses is a whole number above zero, or leave it empty.');
        return;
      }
      body.maxUses = uses;
    }
    if (fresh.starts) {
      const iso = startOfDay(fresh.starts);
      if (!iso) {
        setCreateError('That start date is not valid.');
        return;
      }
      body.startsAt = iso;
    }
    if (fresh.ends) {
      const iso = endOfDay(fresh.ends);
      if (!iso) {
        setCreateError('That end date is not valid.');
        return;
      }
      body.expiresAt = iso;
    }

    setCreating(true);
    const result = await createPromo(body);
    setCreating(false);
    if (result.ok) {
      setRows((prev) => [result.data, ...(prev ?? [])]);
      setEdits((prev) => ({ ...prev, [result.data.id]: editOf(result.data) }));
      setFresh(EMPTY);
      setNotice(`${result.data.code} is ready. Customers can use it at checkout now.`);
      return;
    }
    setCreateError(messageOf(result.error));
  }

  async function save(promo: AdminPromo) {
    const draft = edits[promo.id];
    if (!draft) return;

    const body: PromoWrite = { isActive: draft.isActive };
    if (draft.maxUses.trim() === '') {
      body.maxUses = null;
    } else {
      const uses = toInt(draft.maxUses);
      if (uses === null || uses < 1) {
        setRowError({ id: promo.id, message: 'Total uses is a whole number above zero, or empty.' });
        return;
      }
      body.maxUses = uses;
    }
    if (draft.ends === '') {
      body.expiresAt = null;
    } else {
      const iso = endOfDay(draft.ends);
      if (!iso) {
        setRowError({ id: promo.id, message: 'That end date is not valid.' });
        return;
      }
      body.expiresAt = iso;
    }

    setBusyId(promo.id);
    setRowError(null);
    setNotice(null);
    const result = await updatePromo(promo.id, body);
    setBusyId(null);
    if (result.ok) {
      setRows((prev) => (prev ?? []).map((r) => (r.id === promo.id ? result.data : r)));
      setEdits((prev) => ({ ...prev, [promo.id]: editOf(result.data) }));
      setNotice(`Saved ${promo.code}.`);
      return;
    }
    setRowError({ id: promo.id, message: messageOf(result.error) });
  }

  async function remove(promo: AdminPromo) {
    setBusyId(promo.id);
    setRowError(null);
    setNotice(null);
    const result = await deletePromo(promo.id);
    setBusyId(null);
    if (result.ok) {
      setRows((prev) => (prev ?? []).filter((r) => r.id !== promo.id));
      setNotice(`Deleted ${promo.code}.`);
      return;
    }
    setRowError({ id: promo.id, message: messageOf(result.error) });
  }

  return (
    <>
      <PageHeader
        title="Promo codes"
        subtitle="Customers type a code at checkout. The discount comes off the items, never off shipping."
      />

      {notice ? (
        <div className="mb-4">
          <Notice tone="ok">{notice}</Notice>
        </div>
      ) : null}

      <Panel title="New code" className="mb-4">
        <form onSubmit={create} noValidate className="flex flex-col gap-3">
          {createError ? <Notice tone="bad">{createError}</Notice> : null}

          <div className="grid gap-3 sm:grid-cols-3">
            <Input
              id="promo-code"
              label="Code"
              placeholder="WELCOME10"
              value={fresh.code}
              hint="3 to 20 letters, numbers, - or _. Customers can type it in any case."
              onChange={(e) => setFresh({ ...fresh, code: e.target.value.toUpperCase() })}
            />
            <Select
              id="promo-kind"
              label="Type"
              value={fresh.kind}
              onChange={(e) => setFresh({ ...fresh, kind: e.target.value as PromoKind, value: '', cap: '' })}
              options={[
                { value: 'percent', label: 'Percentage off' },
                { value: 'flat', label: 'Rupees off' },
              ]}
            />
            {fresh.kind === 'percent' ? (
              <Input
                id="promo-value"
                label="Percent off"
                inputMode="numeric"
                placeholder="10"
                value={fresh.value}
                hint="1 to 100."
                onChange={(e) => setFresh({ ...fresh, value: e.target.value })}
              />
            ) : (
              <PaiseField
                id="promo-value"
                label="Rupees off"
                placeholder="200"
                value={fresh.value}
                onChange={(next) => setFresh({ ...fresh, value: next })}
              />
            )}
          </div>

          <div className="grid gap-3 sm:grid-cols-3">
            {fresh.kind === 'percent' ? (
              <PaiseField
                id="promo-cap"
                label="Most it can take off (optional)"
                placeholder="300"
                value={fresh.cap}
                onChange={(next) => setFresh({ ...fresh, cap: next })}
              />
            ) : null}
            <PaiseField
              id="promo-min"
              label="Minimum order (optional)"
              placeholder="500"
              value={fresh.min}
              onChange={(next) => setFresh({ ...fresh, min: next })}
            />
            <Input
              id="promo-max-uses"
              label="Total uses (optional)"
              inputMode="numeric"
              placeholder="No limit"
              value={fresh.maxUses}
              hint="First come, first served."
              onChange={(e) => setFresh({ ...fresh, maxUses: e.target.value })}
            />
          </div>

          <div className="grid gap-3 sm:grid-cols-3">
            <Input
              id="promo-starts"
              type="date"
              label="Starts (optional)"
              value={fresh.starts}
              onChange={(e) => setFresh({ ...fresh, starts: e.target.value })}
            />
            <Input
              id="promo-ends"
              type="date"
              label="Ends (optional)"
              value={fresh.ends}
              hint="Works until the end of that day."
              onChange={(e) => setFresh({ ...fresh, ends: e.target.value })}
            />
            <Input
              id="promo-description"
              label="Note to yourself (optional)"
              placeholder="Diwali post on Instagram"
              value={fresh.description}
              onChange={(e) => setFresh({ ...fresh, description: e.target.value })}
            />
          </div>

          <Checkbox
            id="promo-one-per-phone"
            label="One use per phone number"
            checked={fresh.onePerPhone}
            onChange={(next) => setFresh({ ...fresh, onePerPhone: next })}
          />

          <div>
            <Button type="submit" variant="primary" disabled={creating}>
              {creating ? 'Creating…' : 'Create code'}
            </Button>
          </div>
        </form>
      </Panel>

      {loading ? (
        <LoadingRows rows={3} />
      ) : error ? (
        <ErrorPanel error={error} what="load promo codes" onRetry={retry} />
      ) : (rows?.length ?? 0) === 0 ? (
        <EmptyPanel
          title="No promo codes yet"
          body="Create one above, then share it on Instagram or WhatsApp."
        />
      ) : (
        <ul className="flex flex-col gap-3">
          {(rows ?? []).map((promo) => {
            const draft = edits[promo.id] ?? editOf(promo);
            const state = standing(promo);
            const failed = rowError?.id === promo.id ? rowError.message : null;
            return (
              <li key={promo.id}>
                <Panel>
                  <div className="flex flex-wrap items-baseline justify-between gap-3">
                    <div className="flex flex-wrap items-center gap-3">
                      <span className="font-mono text-lg font-bold text-bone">{promo.code}</span>
                      <Badge tone={state.tone}>{state.label}</Badge>
                    </div>
                    <span className="font-mono text-2xs uppercase tracking-[0.1em] text-dim">
                      Used {promo.usedCount}
                      {promo.maxUses != null ? ` of ${promo.maxUses}` : ''}
                    </span>
                  </div>
                  <p className="mt-1 text-sm text-muted">
                    {describe(promo)}
                    {promo.onePerPhone ? ' · once per phone number' : ''}
                    {promo.startsAt ? ` · from ${dayOf(promo.startsAt)}` : ''}
                  </p>
                  {promo.description ? (
                    <p className="mt-1 text-xs text-dim">{promo.description}</p>
                  ) : null}

                  <div className="mt-3 grid gap-3 sm:grid-cols-2">
                    <Input
                      id={`promo-uses-${promo.id}`}
                      label="Total uses"
                      inputMode="numeric"
                      placeholder="No limit"
                      value={draft.maxUses}
                      onChange={(e) =>
                        setEdits((p) => ({ ...p, [promo.id]: { ...draft, maxUses: e.target.value } }))
                      }
                    />
                    <Input
                      id={`promo-end-${promo.id}`}
                      type="date"
                      label="Ends"
                      value={draft.ends}
                      onChange={(e) =>
                        setEdits((p) => ({ ...p, [promo.id]: { ...draft, ends: e.target.value } }))
                      }
                    />
                  </div>

                  <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
                    <Checkbox
                      id={`promo-active-${promo.id}`}
                      label="Active"
                      checked={draft.isActive}
                      onChange={(next) =>
                        setEdits((p) => ({ ...p, [promo.id]: { ...draft, isActive: next } }))
                      }
                    />
                    <div className="flex flex-wrap items-center gap-2">
                      <Button
                        variant="ghost"
                        disabled={busyId === promo.id}
                        onClick={() => void save(promo)}
                      >
                        {busyId === promo.id ? 'Saving…' : 'Save'}
                      </Button>
                      <ConfirmButton
                        label="Delete"
                        confirmLabel="Delete it"
                        question="Delete this code?"
                        variant="quiet"
                        disabled={busyId === promo.id}
                        onConfirm={() => void remove(promo)}
                      />
                    </div>
                  </div>
                  {failed ? (
                    <div className="mt-3">
                      <Notice tone="bad">{failed}</Notice>
                    </div>
                  ) : null}
                </Panel>
              </li>
            );
          })}
        </ul>
      )}
    </>
  );
}
