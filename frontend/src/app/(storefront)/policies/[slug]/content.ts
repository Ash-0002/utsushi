/**
 * ⚠ DRAFT COPY — NOT LEGAL ADVICE.
 *
 * These four documents were written to be readable by a customer, not to be
 * filed anywhere. Nobody with a law degree has seen them. Before the shop
 * takes real money they need a read-through by someone qualified in Indian
 * consumer and e-commerce law (Consumer Protection (E-Commerce) Rules 2020,
 * the IT Act / SPDI rules for the privacy page, and GST invoicing).
 *
 * Every `[BRACKETED]` string below is a deliberate blank: the legal entity,
 * its registered address, its contact email, its GSTIN and the effective date
 * are not invented here. Fill them in — do not guess them — and search this
 * file for `[` before launch.
 *
 * The two shipping amounts are read from the same seeded settings the API
 * uses (`flat_shipping_paise`, `free_shipping_threshold_paise` in
 * backend/migrations/0006). If those settings change, change them here too,
 * or better, make this page read them from the API.
 */

import { formatPaise } from '@/lib/money';
import type { ShopConfig } from '@/types/shop-config';

export const POLICY_SLUGS = ['shipping', 'returns', 'privacy', 'terms'] as const;

export type PolicySlug = (typeof POLICY_SLUGS)[number];

export interface PolicySection {
  heading: string;
  /** Plain paragraphs. No markdown, no HTML — these render as <p>. */
  paragraphs?: readonly string[];
  bullets?: readonly string[];
}

export interface PolicyDoc {
  slug: PolicySlug;
  title: string;
  /** One sentence under the heading, and the page's meta description. */
  summary: string;
  /** Replace with the date this copy was last reviewed. */
  effective: string;
  sections: readonly PolicySection[];
}

/*
 * Shipping numbers are NOT written here.
 *
 * They used to be, as two constants copied from the settings table, and that
 * is a quiet way to publish a false promise: the server prices every order
 * from `settings`, so the moment somebody changes the threshold in the admin
 * panel this page keeps advertising the old one. A policy page is the worst
 * place for that, because it is the page a customer quotes back at you.
 *
 * `shippingCostBullets` below takes the live config instead. When the config
 * cannot be read it says where to find the real figure rather than guessing
 * one — a policy page with no number is merely unhelpful; a policy page with
 * the wrong number is a promise you did not mean to make.
 */

/**
 * Marker for the one section whose text depends on live settings. The page
 * swaps it for real bullets via `withShippingCosts` below. A unique array
 * identity is used rather than a magic string so a typo cannot silently
 * fail to match.
 */
const SHIPPING_COST_PLACEHOLDER: readonly string[] = [];

/**
 * The live shipping bullets.
 *
 * "or more", not "over": `order_service.go` ships free when
 * `subtotal >= threshold`, so an order of exactly the threshold is free.
 * "over" would be wrong at that one boundary, which is precisely the order
 * a customer builds on purpose after reading the banner.
 */
function shippingCostBullets(config: ShopConfig | null): readonly string[] {
  if (!config) {
    return [
      'Shipping is a flat fee per order, waived above a threshold.',
      'The exact figures are shown in your cart and before you confirm the order.',
    ];
  }
  const flat = `Flat ${formatPaise(config.flatShippingPaise)} per order, anywhere we deliver.`;
  if (config.freeShippingThresholdPaise <= 0) return [flat];
  return [
    flat,
    `Free on orders of ${formatPaise(config.freeShippingThresholdPaise)} or more.`,
  ];
}

/**
 * Returns the doc with live shipping figures substituted. Any doc without the
 * placeholder is returned untouched, so adding a policy page needs no change
 * here.
 */
export function withShippingCosts(doc: PolicyDoc, config: ShopConfig | null): PolicyDoc {
  if (!doc.sections.some((s) => s.bullets === SHIPPING_COST_PLACEHOLDER)) return doc;
  return {
    ...doc,
    sections: doc.sections.map((section) =>
      section.bullets === SHIPPING_COST_PLACEHOLDER
        ? { ...section, bullets: shippingCostBullets(config) }
        : section,
    ),
  };
}

const EFFECTIVE = '[DATE]';

const SHIPPING: PolicyDoc = {
  slug: 'shipping',
  title: 'Shipping',
  summary:
    'Everything is made to order, so dispatch takes 3–5 working days and then the courier takes 2–6 more.',
  effective: EFFECTIVE,
  sections: [
    {
      heading: 'Nothing is held in stock',
      paragraphs: [
        'We do not keep a shelf of finished objects. When your order arrives it goes on the print queue, and the printer runs it in the order the queue came in. That is why there is a dispatch window rather than a same-day promise.',
      ],
    },
    {
      heading: 'How long it takes',
      bullets: [
        'Dispatch: 3 to 5 working days from the day the order is confirmed. Sunday and public holidays are not working days.',
        'Courier: a further 2 to 6 days depending on the pincode. Metros are usually at the fast end, smaller towns at the slow end.',
        'Large or multi-part orders can take longer. If yours will, we tell you on WhatsApp before the print starts, not after.',
      ],
      paragraphs: [
        'Orders are dispatched from Noida, Uttar Pradesh. You get a courier name and a tracking number on WhatsApp the day the parcel leaves.',
      ],
    },
    {
      heading: 'What shipping costs',
      bullets: SHIPPING_COST_PLACEHOLDER,
      paragraphs: [
        'The exact figure is shown before you confirm the order, and it is calculated by our server, not by this page.',
      ],
    },
    {
      heading: 'Where we deliver',
      paragraphs: [
        'India only, for now. We do not ship outside India, and we cannot deliver to a PO box or an APO address.',
        'We need a full street address with a landmark and a working mobile number. Couriers in India call before delivery far more often than they ring a doorbell, so a reachable number matters more than the address.',
      ],
    },
    {
      heading: 'If something goes wrong in transit',
      paragraphs: [
        'If tracking stops moving for more than five days, or the courier marks a delivery you did not receive, message us. We chase the courier ourselves rather than asking you to.',
        'A parcel that arrives damaged is covered by the returns policy: photograph it before you unpack any further and tell us within 48 hours.',
      ],
    },
    {
      heading: 'Who we are',
      paragraphs: [
        'Shipping is operated by [BUSINESS NAME], [ADDRESS]. Questions: [EMAIL], or WhatsApp.',
      ],
    },
  ],
};

const RETURNS: PolicyDoc = {
  slug: 'returns',
  title: 'Returns and reprints',
  summary:
    'Made-to-order prints cannot be returned for a change of mind. Anything damaged or wrong is reprinted free.',
  effective: EFFECTIVE,
  sections: [
    {
      heading: 'The short version',
      bullets: [
        'Damaged in transit, misprinted, or not the object you ordered: we reprint it free, or refund it. Your choice.',
        'Printed correctly and you have changed your mind: we cannot take it back.',
        'Either way, tell us within 48 hours of delivery and send a photograph.',
      ],
    },
    {
      heading: 'Why a change of mind is not returnable',
      paragraphs: [
        'Every object is printed for your order, in the colour and material you picked. It is not pulled from stock and it cannot go back into stock — a returned print has nowhere to go but the bin. That is what "made to order" means here, and it is why the product pages carry the dimensions, the weight and the material rather than a single flattering photograph.',
        'If you are unsure whether something will fit, ask before you order. We would rather answer a question than print the wrong thing.',
      ],
    },
    {
      heading: 'Damaged on arrival',
      paragraphs: [
        'Prints are small, plastic and posted through the Indian courier network, so this does happen. If the object is cracked, snapped or crushed when it reaches you, we print it again and send it at our cost. There is no form to fill in.',
      ],
      bullets: [
        'Report it within 48 hours of delivery.',
        'Send at least one photograph of the damage, and one of the packaging it arrived in — that is what tells us whether to change how we pack.',
        'Keep the parcel until we have replied. We may ask for one more photograph; we will not ask you to post it back at your own cost.',
      ],
    },
    {
      heading: 'Wrong item, wrong colour, bad print',
      paragraphs: [
        'If we sent the wrong thing, printed it in the wrong colour, or the print has a defect that we should have caught before packing — stringing across a face, a layer shift, a part that will not assemble — that is our mistake. Same remedy: a reprint, or a refund if you would rather not wait for another print.',
      ],
    },
    {
      heading: 'Custom prints from your own file',
      paragraphs: [
        'A custom job is quoted and approved before it is printed, so the agreed quote is the specification. If the finished print does not match what was agreed, we reprint it.',
        'If the model itself has the problem — a wall too thin to survive, a tolerance that does not fit the part it was made for, a scale set in the wrong units — we will tell you what we think before printing. Once you approve it, a reprint of the same file is a new job at a new price.',
      ],
    },
    {
      heading: 'Refunds',
      paragraphs: [
        'Approved refunds go back to the account the payment came from, within 7 working days of us agreeing to it. UPI refunds usually land the same day. Shipping is refunded along with a damaged or wrong item.',
      ],
    },
    {
      heading: 'How to tell us',
      paragraphs: [
        'WhatsApp is fastest and lets you attach the photograph in the same message. Email [EMAIL] also reaches us. Quote your order number — it is in the message we sent when the order went on the queue.',
      ],
    },
  ],
};

const PRIVACY: PolicyDoc = {
  slug: 'privacy',
  title: 'Privacy',
  summary:
    'We collect what it takes to print and post your order, use it for nothing else, and sell it to nobody.',
  effective: EFFECTIVE,
  sections: [
    {
      heading: 'What we collect',
      bullets: [
        'Your name, so the parcel has somebody on it.',
        'Your phone number, because order updates go out on WhatsApp and because couriers in India call before delivering.',
        'Your delivery address and pincode.',
        'Your email address, only if you choose to give it — it is optional everywhere on this site.',
        'What you ordered, what it cost, and anything you typed in the order note.',
        'For a custom quote: your description, any model file and any reference photograph you upload.',
      ],
      paragraphs: [
        'There is no customer account on this site, so there is no password to lose. The cart lives in your own browser, not on our server.',
      ],
    },
    {
      heading: 'What we use it for',
      paragraphs: [
        'To print your order, pack it, hand it to a courier, tell you where it is, and answer you if something goes wrong. Nothing else.',
        'We do not send marketing messages to a number that gave us an order. If we ever start a list, it will be one you ask to join.',
      ],
    },
    {
      heading: 'Who else sees it',
      bullets: [
        'The courier: your name, address and phone number, because that is what a label is.',
        'WhatsApp: the messages we exchange with you, under their own terms.',
        'Our payment provider: whatever they need to take the payment. We never see or store your card or UPI credentials.',
        'Our hosting and database providers, who store the data on our behalf and do not use it.',
      ],
      paragraphs: [
        'We do not sell your details, rent them, trade them or hand them to a data broker. There is no advertising network on this site.',
      ],
    },
    {
      heading: 'Your model files are private',
      paragraphs: [
        'A model file you upload for a quote is your design. It is stored in a private bucket, served to us only through a short-lived link, and never published, reused for another customer, put on the shop, or posted on Instagram without you asking us to.',
        'Quote files and reference photographs are deleted 180 days after the quote was last touched. Files attached to a quote you accepted and ordered are kept with the order while we may still need to reprint it.',
      ],
    },
    {
      heading: 'How long we keep the rest',
      paragraphs: [
        'Order records are kept as long as tax and accounting rules require, because an invoice has to exist for as long as it has to exist. Messages and quote enquiries that never became orders are cleared out once they are stale.',
      ],
    },
    {
      heading: 'Asking us to show or delete it',
      paragraphs: [
        'Write to [EMAIL] with your order number and we will tell you what we hold about you, correct anything wrong, or delete what we are not legally required to keep. We will not ask you to prove who you are beyond the phone number the order was placed with.',
      ],
    },
    {
      heading: 'Cookies and analytics',
      paragraphs: [
        'This site sets no advertising cookies and runs no cross-site tracking. Your cart is kept in your browser’s own storage so it survives a reload. If we add analytics later, it will be the kind that counts pages rather than people, and this paragraph will say so.',
      ],
    },
    {
      heading: 'Who holds the data',
      paragraphs: [
        'The business responsible is [BUSINESS NAME], [ADDRESS]. Privacy questions go to [EMAIL].',
      ],
    },
  ],
};

const TERMS: PolicyDoc = {
  slug: 'terms',
  title: 'Terms',
  summary:
    'Who we are, how an order works, what the prices mean and which law applies if we fall out.',
  effective: EFFECTIVE,
  sections: [
    {
      heading: 'Who we are',
      paragraphs: [
        'This site is operated by [BUSINESS NAME], registered at [ADDRESS], GSTIN [GSTIN]. You can reach us at [EMAIL] or on WhatsApp. Using this site means you accept what is written on this page.',
      ],
    },
    {
      heading: 'How an order works',
      bullets: [
        'You place an order on the site. That is an offer, not a contract.',
        'We confirm it on WhatsApp. At that point we have agreed to print it, and the dispatch window in the shipping policy starts.',
        'We may decline an order — a model we are not able to print well, an address we cannot reach, a part we are not willing to make (see below). If we decline after you have paid, you get all of it back.',
      ],
      paragraphs: [
        'Custom jobs work the other way around: you describe what you need, we send a price, and nothing is printed until you approve that price.',
      ],
    },
    {
      heading: 'Prices and payment',
      bullets: [
        'All prices on this site are in Indian rupees and include GST.',
        'Shipping is shown separately before you confirm.',
        'The price your order is charged at is the price our server calculates when the order is created, not a price held in your browser from an earlier visit.',
        'A price shown wrongly because of an obvious error on our side does not bind us. We will tell you and let you decide whether to go ahead at the right price.',
      ],
    },
    {
      heading: 'What a 3D print is',
      paragraphs: [
        'These are machine-made plastic objects, printed in layers. Layer lines are visible, colours vary slightly between spools, and dimensions carry a tolerance of a few tenths of a millimetre. Each page lists the material, the layer height and the size so you know what is coming.',
        'Plastics soften with heat. Nothing we print is dishwasher-safe, oven-safe, food-contact certified, UV-stable outdoors indefinitely, or suitable for carrying weight above a person.',
      ],
    },
    {
      heading: 'What we will not print',
      bullets: [
        'Anything load-bearing or safety-critical — a part whose failure could hurt somebody.',
        'Weapons or weapon components.',
        'A copy of somebody else’s product, or a licensed character or logo you do not own the rights to.',
        'Anything illegal under Indian law.',
      ],
      paragraphs: [
        'When you send us a file or a description, you are telling us you have the right to have it printed. If a rights holder comes to us about something you asked for, that is on you and not on us.',
      ],
    },
    {
      heading: 'Your file stays yours',
      paragraphs: [
        'Uploading a model gives us permission to print it for your order and nothing more. We do not acquire your design, publish it or print it for anybody else. See the privacy page for how long we keep it.',
        'Everything on this site that is ours — the photographs, the product text, the layout — stays ours.',
      ],
    },
    {
      heading: 'What we are liable for',
      paragraphs: [
        'If we get your order wrong, we fix it: a reprint or a refund, as set out in the returns policy. Beyond that, our liability for any order is limited to what you paid for it. We are not liable for what an object was going to be used for, or for a loss that follows from a print that failed.',
        'Nothing here takes away a right you have under the Consumer Protection Act, 2019, and nothing here is meant to.',
      ],
    },
    {
      heading: 'Changes to these terms',
      paragraphs: [
        'We may update this page. The version that applies to your order is the one that was on the site when the order was confirmed, so we keep the dated versions.',
      ],
    },
    {
      heading: 'Which law applies',
      paragraphs: [
        'These terms are governed by the laws of India. Any dispute goes to the courts at [ADDRESS] — that is, the courts where the business is registered.',
      ],
    },
  ],
};

export const POLICIES: Record<PolicySlug, PolicyDoc> = {
  shipping: SHIPPING,
  returns: RETURNS,
  privacy: PRIVACY,
  terms: TERMS,
};

export function isPolicySlug(value: string): value is PolicySlug {
  return (POLICY_SLUGS as readonly string[]).includes(value);
}
