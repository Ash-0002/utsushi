import Link from 'next/link';
import { formatPaise } from '@/lib/money';
import { getShopConfig } from '@/lib/shop-config';

/**
 * The moving announcement across the top of the storefront.
 *
 * Two rules shape this component.
 *
 * 1. It never states a number of its own. The threshold is read from
 *    GET /api/v1/shop-config, which reads the same settings row
 *    (free_shipping_threshold_paise) that order_service.go uses to price an
 *    order. If the read fails the bar renders nothing: a missing bar costs
 *    nothing, a bar promising free delivery that checkout then charges for is
 *    the site lying to a customer about money. For the same reason the copy
 *    says "or more" — the server ships free at exactly the threshold.
 *
 * 2. Continuous movement is a real barrier (vestibular disorders, ADHD,
 *    dyslexia), so the motion is optional in three ways: it is absent
 *    entirely under prefers-reduced-motion, it pauses on hover, and it pauses
 *    on keyboard focus — which works because the moving text is a real link
 *    to the shipping policy, where the same terms sit still and in full. The
 *    cart repeats the threshold statically too, so no one has to read moving
 *    text to learn the price of delivery. The animation itself is a CSS
 *    transform (.uts-marquee in globals.css); <marquee> is deprecated and
 *    unstoppable.
 */
export async function AnnouncementBar() {
  const config = await getShopConfig();
  if (!config) return null;

  const thresholdPaise = Math.trunc(config.freeShippingThresholdPaise);
  // 0 is how the settings table switches free shipping off; with no offer to
  // announce, the bar has nothing to say.
  if (thresholdPaise <= 0) return null;

  const dispatch =
    config.dispatchDaysMin > 0 && config.dispatchDaysMax >= config.dispatchDaysMin
      ? ` · Made to order in Noida, dispatched in ${config.dispatchDaysMin}–${config.dispatchDaysMax} working days`
      : '';

  const message = `Free delivery on orders of ${formatPaise(thresholdPaise)} or more${dispatch}`;

  return (
    <section
      aria-label="Shop announcement"
      className="uts-marquee border-b border-line bg-band"
    >
      <div className="uts-marquee__track py-2">
        {/* The item carries the width; the link inside hugs its own text, so
            the focus ring outlines the words rather than the whole bar. */}
        <div className="uts-marquee__item">
          <Link
            href="/policies/shipping"
            className="font-mono text-2xs uppercase tracking-[0.12em] text-muted transition-colors hover:text-accent focus-visible:text-accent"
          >
            {message}
          </Link>
        </div>
        {/*
          The second copy exists only so the loop has no visible seam. It is
          hidden from assistive technology, and it holds a span rather than a
          link so there is no focusable element inside aria-hidden.
        */}
        <div aria-hidden="true" className="uts-marquee__item uts-marquee__dupe">
          <span className="font-mono text-2xs uppercase tracking-[0.12em] text-muted">
            {message}
          </span>
        </div>
      </div>
    </section>
  );
}
