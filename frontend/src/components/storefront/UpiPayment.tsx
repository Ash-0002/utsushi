'use client';

import { useEffect, useState } from 'react';
import { formatPaise } from '@/lib/money';
import { buttonClasses } from '@/components/ui';

/**
 * The phase 1 payment hand-off: a UPI deep link plus a QR of the same link.
 *
 * Why both, and why neither alone is enough:
 *
 *   - On a PHONE, tapping `upi://pay?...` opens GPay / PhonePe / Paytm with
 *     the payee, amount and order number already filled in. A QR is useless
 *     here: you cannot scan the screen you are holding.
 *   - On a DESKTOP, nothing is registered for the `upi://` scheme, so the
 *     link does nothing at all. The QR is the only path: scan it off the
 *     monitor with the phone that has the UPI app.
 *
 * Which one the visitor needs is decided by the device, and user-agent
 * sniffing gets that wrong often enough to matter (tablets, desktop mode on
 * a phone, in-app browsers). So both are always rendered and CSS `order`
 * puts the likely one first: button first on narrow screens, QR first from
 * `sm` up. No detection, nothing to get wrong.
 *
 * The amount is printed next to the QR on purpose. The customer should be
 * able to compare what we claim to be charging against what their UPI app
 * shows before they approve it. A QR whose encoded amount differs from the
 * displayed one is exactly how payment QR fraud works, and the only defence
 * a customer has is being shown both.
 */
export function UpiPayment({
  upiUri,
  totalPaise,
  orderNumber,
  whatsappUrl,
}: {
  upiUri: string;
  totalPaise: number;
  orderNumber: string;
  whatsappUrl?: string;
}) {
  // No VPA configured yet. Say so plainly rather than rendering a dead
  // button and an empty QR box.
  if (!upiUri) {
    return (
      <section className="rounded-lg border border-line bg-panel px-5 py-5">
        <h2 className="font-mono text-[11px] tracking-widest text-dim">PAYMENT</h2>
        <p className="mt-3 text-sm leading-relaxed text-muted">
          We will send payment details on WhatsApp along with your order confirmation. Nothing is
          due on this page.
        </p>
        {whatsappUrl ? (
          <a
            href={whatsappUrl}
            className={`${buttonClasses('ghost')} mt-4`}
            target="_blank"
            rel="noopener noreferrer"
          >
            MESSAGE US ON WHATSAPP
          </a>
        ) : null}
      </section>
    );
  }

  const vpa = vpaFrom(upiUri);

  return (
    <section className="rounded-lg border border-accent/40 bg-panel">
      <h2 className="flex items-baseline justify-between border-b border-line px-5 py-3">
        <span className="font-mono text-[11px] tracking-widest text-accent">PAY NOW</span>
        <span className="font-mono text-lg font-bold text-accent">{formatPaise(totalPaise)}</span>
      </h2>

      <div className="flex flex-col gap-6 px-5 py-6">
        {/* QR first from sm up: a desktop visitor has no other route. */}
        <div className="order-2 sm:order-1">
          <p className="font-mono text-[10px] tracking-widest text-dim">
            SCAN WITH ANY UPI APP
          </p>
          <div className="mt-3 flex flex-col gap-4 min-[420px]:flex-row min-[420px]:items-start">
            <UpiQr uri={upiUri} label={`UPI payment QR code for order ${orderNumber}`} />
            <div className="min-w-0 text-sm leading-relaxed text-muted">
              <p>
                Open GPay, PhonePe, Paytm or your bank app and scan this. The amount and your
                order number fill in by themselves.
              </p>
              <p className="mt-3">
                Check your app shows{' '}
                <span className="font-mono font-semibold text-bone">{formatPaise(totalPaise)}</span>{' '}
                before you approve it.
              </p>
            </div>
          </div>
        </div>

        {/* Deep link first on a phone, where it is the whole interaction. */}
        <div className="order-1 sm:order-2">
          <a href={upiUri} className={`${buttonClasses('primary')} w-full sm:w-auto`}>
            OPEN UPI APP &rarr;
          </a>
          <p className="mt-2 font-mono text-[10px] tracking-widest text-dim">
            PAYING ON THIS PHONE? TAP ABOVE INSTEAD OF SCANNING
          </p>
        </div>

        {vpa ? (
          <div className="order-3 border-t border-line pt-5">
            <p className="font-mono text-[10px] tracking-widest text-dim">
              OR SEND MANUALLY
            </p>
            <dl className="mt-3 grid gap-2 text-sm sm:grid-cols-[auto_1fr] sm:gap-x-5">
              <dt className="text-muted">UPI ID</dt>
              <dd className="font-mono break-all text-bone">{vpa}</dd>
              <dt className="text-muted">Amount</dt>
              <dd className="font-mono text-bone">{formatPaise(totalPaise)}</dd>
              <dt className="text-muted">Note</dt>
              <dd className="font-mono text-bone">{orderNumber}</dd>
            </dl>
            <p className="mt-3 text-sm leading-relaxed text-muted">
              Put the order number in the payment note. It is how we match your transfer to your
              print.
            </p>
          </div>
        ) : null}

        <p className="order-4 border-t border-line pt-5 text-sm leading-relaxed text-muted">
          We confirm every payment in our own bank app before anything goes on the plate, so you
          do not need to send us a screenshot. If something looks wrong, message us and we will
          sort it out before printing.
        </p>
      </div>
    </section>
  );
}

/**
 * Renders the QR as an <img> from a data URL.
 *
 * Not a <canvas>, though that is the library's headline API: toCanvas writes
 * inline width/height onto the element, and an inline style beats a Tailwind
 * class. The first version of this did use a canvas, and the QR rendered at
 * the library's 320px instead of the 160px the class asked for — which on a
 * 390px phone squeezed the instructions beside it into a two-word column. An
 * <img> takes its size from CSS, so the box is decided in one place.
 *
 * The PNG is generated at 2x the display size so it stays sharp on a retina
 * screen. Error correction level M, not the default L: a monitor
 * photographed at an angle in a dim room is a worse scanning surface than
 * paper, and M tolerates roughly 15% damage for a small size increase.
 */
function UpiQr({ uri, label }: { uri: string; label: string }) {
  const [src, setSrc] = useState<string | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const { default: QRCode } = await import('qrcode');
        const url = await QRCode.toDataURL(uri, {
          errorCorrectionLevel: 'M',
          margin: 1,
          width: 384,
          color: { dark: '#0c0d10', light: '#f4f1ea' },
        });
        if (!cancelled) setSrc(url);
      } catch (err) {
        /*
         * Say why, loudly. The catch used to swallow this, which made the
         * commonest cause — `qrcode` missing because npm install has not
         * been run since it was added — look identical to a real bug: a
         * grey box in the UI and a completely silent console. The person
         * best placed to fix it got the least information about it.
         */
        console.error(
          '[UpiPayment] QR generation failed. If this says the qrcode module ' +
            'is missing, run `npm install` in frontend/.',
          err,
        );
        if (!cancelled) setFailed(true);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [uri]);

  const box = 'h-48 w-48 shrink-0 rounded border border-line';

  if (failed) {
    return (
      <div
        className={`${box} flex items-center justify-center p-4 text-center font-mono text-[10px] leading-relaxed tracking-wide text-dim`}
      >
        QR DID NOT LOAD. USE THE UPI ID BELOW. (CONSOLE HAS THE REASON.)
      </div>
    );
  }

  // Reserve the space before the image arrives so the block does not jump.
  if (!src) return <div className={`${box} bg-panel-2`} aria-hidden="true" />;

  /* eslint-disable-next-line @next/next/no-img-element -- a data URL, so there
     is nothing for the image optimiser to fetch or cache. */
  return <img src={src} alt={label} className={`${box} bg-bone`} />;
}

/**
 * Pulls the payee address out of the deep link for the manual fallback.
 * Returns an empty string on anything unparseable: a wrong UPI ID shown as
 * fact is worse than no UPI ID, because the customer would pay a stranger.
 */
function vpaFrom(uri: string): string {
  const match = /[?&]pa=([^&]+)/.exec(uri);
  const raw = match?.[1];
  if (!raw) return '';
  let value: string;
  try {
    value = decodeURIComponent(raw);
  } catch {
    return '';
  }
  // A VPA is `handle@provider`. Anything else did not come from our settings.
  return /^[\w.\-_]{2,64}@[A-Za-z]{2,64}$/.test(value) ? value : '';
}
