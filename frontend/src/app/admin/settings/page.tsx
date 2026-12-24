/**
 * /admin/settings — a typed form over the nine known keys.
 *
 * The settings table is TEXT/TEXT, so every value goes back as a string. The
 * two money keys are typed in rupees and converted to paise here, at the edge
 * of the form; nothing downstream divides by 100 again. PUT takes a partial
 * map, so only the keys that actually changed are sent — an unknown key would
 * be a 422, and a resent identical value is noise in the audit trail.
 */

'use client';

import { useCallback, useEffect, useState } from 'react';
import { Button, Input } from '@/components/ui';
import { getSettings, putSettings } from '@/lib/admin-api';
import {
  Checkbox,
  ErrorPanel,
  LoadingRows,
  Notice,
  PageHeader,
  PaiseField,
  Textarea,
  paiseToRupeeInput,
  rupeesToPaise,
} from '@/components/admin';
import type { AdminSettings, SettingKey } from '@/types/admin';
import type { ApiErrorBody } from '@/types';

interface FormState {
  whatsapp_number: string;
  upi_vpa: string;
  upi_payee_name: string;
  flatShippingRupees: string;
  freeShippingRupees: string;
  dispatch_days_min: string;
  dispatch_days_max: string;
  shop_announcement: string;
  accepting_orders: boolean;
  electricityRupees: string;
  printer_power_watts: string;
}

function toForm(settings: AdminSettings): FormState {
  const flat = Number.parseInt(settings.flat_shipping_paise ?? '', 10);
  const free = Number.parseInt(settings.free_shipping_threshold_paise ?? '', 10);
  const rate = Number.parseInt(settings.electricity_rate_per_kwh_paise ?? '', 10);
  return {
    whatsapp_number: settings.whatsapp_number ?? '',
    upi_vpa: settings.upi_vpa ?? '',
    upi_payee_name: settings.upi_payee_name ?? '',
    flatShippingRupees: Number.isFinite(flat) ? paiseToRupeeInput(flat) : '',
    freeShippingRupees: Number.isFinite(free) ? paiseToRupeeInput(free) : '',
    dispatch_days_min: settings.dispatch_days_min ?? '',
    dispatch_days_max: settings.dispatch_days_max ?? '',
    shop_announcement: settings.shop_announcement ?? '',
    accepting_orders: (settings.accepting_orders ?? 'true').toLowerCase() === 'true',
    electricityRupees: Number.isFinite(rate) ? paiseToRupeeInput(rate) : '',
    printer_power_watts: settings.printer_power_watts ?? '',
  };
}

function isWholeNumber(value: string): boolean {
  return /^\d+$/.test(value.trim());
}

export default function AdminSettingsPage() {
  const [loaded, setLoaded] = useState<AdminSettings | null>(null);
  const [form, setForm] = useState<FormState | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [saveError, setSaveError] = useState<ApiErrorBody | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [notice, setNotice] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [attempt, setAttempt] = useState(0);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    void (async () => {
      const result = await getSettings();
      if (cancelled) return;
      setLoading(false);
      if (result.ok) {
        setLoaded(result.data);
        setForm(toForm(result.data));
      } else {
        setError(result.error);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [attempt]);

  function set<K extends keyof FormState>(key: K, value: FormState[K]) {
    setForm((prev) => (prev ? { ...prev, [key]: value } : prev));
    setErrors((prev) => (prev[key as string] ? { ...prev, [key as string]: '' } : prev));
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (!form || !loaded) return;

    const found: Record<string, string> = {};
    const flatPaise = rupeesToPaise(form.flatShippingRupees);
    const freePaise = rupeesToPaise(form.freeShippingRupees);
    if (form.flatShippingRupees.trim() !== '' && flatPaise === null) {
      found.flatShippingRupees = 'Rupees, up to two decimals.';
    }
    if (form.freeShippingRupees.trim() !== '' && freePaise === null) {
      found.freeShippingRupees = 'Rupees, up to two decimals.';
    }
    if (!isWholeNumber(form.dispatch_days_min)) found.dispatch_days_min = 'Whole days.';
    if (!isWholeNumber(form.dispatch_days_max)) found.dispatch_days_max = 'Whole days.';
    if (
      isWholeNumber(form.dispatch_days_min) &&
      isWholeNumber(form.dispatch_days_max) &&
      Number.parseInt(form.dispatch_days_min, 10) > Number.parseInt(form.dispatch_days_max, 10)
    ) {
      found.dispatch_days_max = 'The maximum cannot be below the minimum.';
    }
    const electricityPaise = rupeesToPaise(form.electricityRupees);
    if (form.electricityRupees.trim() !== '' && electricityPaise === null) {
      found.electricityRupees = 'Rupees, up to two decimals.';
    }
    if (form.printer_power_watts.trim() !== '' && !isWholeNumber(form.printer_power_watts)) {
      found.printer_power_watts = 'Whole watts.';
    }
    if (form.whatsapp_number.trim() !== '' && !/^\+?[0-9\s-]{10,16}$/.test(form.whatsapp_number)) {
      found.whatsapp_number = 'Digits, optionally with +91.';
    }
    setErrors(found);
    if (Object.keys(found).length > 0) return;

    const next: Record<SettingKey, string> = {
      whatsapp_number: form.whatsapp_number.trim(),
      upi_vpa: form.upi_vpa.trim(),
      upi_payee_name: form.upi_payee_name.trim(),
      flat_shipping_paise: String(flatPaise ?? 0),
      free_shipping_threshold_paise: String(freePaise ?? 0),
      dispatch_days_min: form.dispatch_days_min.trim(),
      dispatch_days_max: form.dispatch_days_max.trim(),
      shop_announcement: form.shop_announcement.trim(),
      accepting_orders: form.accepting_orders ? 'true' : 'false',
      electricity_rate_per_kwh_paise:
        form.electricityRupees.trim() === '' ? '' : String(electricityPaise ?? 0),
      printer_power_watts: form.printer_power_watts.trim(),
    };

    const patch: AdminSettings = {};
    for (const [key, value] of Object.entries(next) as [SettingKey, string][]) {
      if ((loaded[key] ?? '') !== value) patch[key] = value;
    }

    if (Object.keys(patch).length === 0) {
      setNotice('Nothing changed.');
      return;
    }

    setSaving(true);
    setSaveError(null);
    setNotice(null);
    const result = await putSettings(patch);
    setSaving(false);
    if (result.ok) {
      const merged: AdminSettings = { ...loaded, ...patch, ...result.data };
      setLoaded(merged);
      setForm(toForm(merged));
      setNotice(`Saved ${Object.keys(patch).length} setting${Object.keys(patch).length === 1 ? '' : 's'}.`);
      return;
    }
    if (result.error.fields) setErrors(result.error.fields);
    setSaveError(result.error);
  }

  return (
    <>
      <PageHeader
        title="Settings"
        subtitle="Values that must change without a deploy."
      />

      {loading ? (
        <LoadingRows rows={5} />
      ) : error ? (
        <ErrorPanel error={error} what="load settings" onRetry={retry} />
      ) : !form ? (
        <ErrorPanel
          error={{ code: 'INTERNAL', message: 'Settings came back empty.' }}
          what="load settings"
          onRetry={retry}
        />
      ) : (
        <form onSubmit={submit} noValidate className="flex max-w-3xl flex-col gap-4">
          {saveError ? <Notice tone="bad">{saveError.message}</Notice> : null}
          {notice ? <Notice tone="ok">{notice}</Notice> : null}

          <div className="rounded-lg border border-line bg-panel p-4">
            <h2 className="mb-4 font-mono text-2xs font-bold uppercase tracking-[0.12em] text-muted">
              Contact and payment
            </h2>
            <div className="grid gap-4 sm:grid-cols-2">
              <Input
                id="s-whatsapp_number"
                label="WhatsApp number"
                inputMode="tel"
                hint="The number orders are sent to. Blank hides the WhatsApp link."
                value={form.whatsapp_number}
                error={errors.whatsapp_number}
                onChange={(e) => set('whatsapp_number', e.target.value)}
              />
              <Input
                id="s-upi_vpa"
                label="UPI VPA"
                placeholder="name@bank"
                hint="Shown to the customer on the payment step."
                value={form.upi_vpa}
                error={errors.upi_vpa}
                onChange={(e) => set('upi_vpa', e.target.value)}
              />
              <Input
                id="s-upi_payee_name"
                label="UPI payee name"
                hint="Must match the name the bank shows, or customers hesitate."
                value={form.upi_payee_name}
                error={errors.upi_payee_name}
                onChange={(e) => set('upi_payee_name', e.target.value)}
              />
            </div>
          </div>

          <div className="rounded-lg border border-line bg-panel p-4">
            <h2 className="mb-4 font-mono text-2xs font-bold uppercase tracking-[0.12em] text-muted">
              Shipping and dispatch
            </h2>
            <div className="grid gap-4 sm:grid-cols-2">
              <PaiseField
                id="s-flatShippingRupees"
                label="Flat shipping"
                placeholder="60"
                value={form.flatShippingRupees}
                error={errors.flatShippingRupees}
                onChange={(next) => set('flatShippingRupees', next)}
              />
              <PaiseField
                id="s-freeShippingRupees"
                label="Free shipping above"
                placeholder="1500"
                value={form.freeShippingRupees}
                error={errors.freeShippingRupees}
                onChange={(next) => set('freeShippingRupees', next)}
              />
              <Input
                id="s-dispatch_days_min"
                label="Dispatch days, minimum"
                inputMode="numeric"
                value={form.dispatch_days_min}
                error={errors.dispatch_days_min}
                onChange={(e) => set('dispatch_days_min', e.target.value)}
              />
              <Input
                id="s-dispatch_days_max"
                label="Dispatch days, maximum"
                inputMode="numeric"
                hint="Used for the dispatch-by date on every order."
                value={form.dispatch_days_max}
                error={errors.dispatch_days_max}
                onChange={(e) => set('dispatch_days_max', e.target.value)}
              />
            </div>
          </div>

          <div className="rounded-lg border border-line bg-panel p-4">
            <h2 className="mb-4 font-mono text-2xs font-bold uppercase tracking-[0.12em] text-muted">
              Shop front
            </h2>
            <div className="flex flex-col gap-4">
              <Textarea
                id="s-shop_announcement"
                label="Announcement"
                rows={2}
                hint="The strip above the header. Keep it short and in caps."
                value={form.shop_announcement}
                onChange={(e) => set('shop_announcement', e.target.value)}
              />
              <Checkbox
                id="s-accepting_orders"
                label="Accepting orders"
                checked={form.accepting_orders}
                onChange={(next) => set('accepting_orders', next)}
                hint="Off makes checkout answer 409 ORDERS_CLOSED. Use it when the printer is down."
              />
            </div>
          </div>

          <div className="rounded-lg border border-line bg-panel p-4">
            <h2 className="mb-1 font-mono text-2xs font-bold uppercase tracking-[0.12em] text-muted">
              Costing
            </h2>
            <p className="mb-4 text-sm text-muted">
              Used only in the admin product form to work out what a print costs you. Customers
              never see these. The electricity rate is the price of one unit (kWh) in rupees.
            </p>
            <div className="grid gap-4 sm:grid-cols-2">
              <PaiseField
                id="s-electricityRupees"
                label="Electricity rate per kWh"
                placeholder="8"
                value={form.electricityRupees}
                error={errors.electricityRupees}
                onChange={(next) => set('electricityRupees', next)}
              />
              <Input
                id="s-printer_power_watts"
                label="Printer power (watts)"
                inputMode="numeric"
                hint="Average draw while printing. 120 is typical."
                value={form.printer_power_watts}
                error={errors.printer_power_watts}
                onChange={(e) => set('printer_power_watts', e.target.value)}
              />
            </div>
          </div>

          <div>
            <Button type="submit" variant="primary" size="lg" disabled={saving}>
              {saving ? 'Saving…' : 'Save settings'}
            </Button>
          </div>
        </form>
      )}
    </>
  );
}
