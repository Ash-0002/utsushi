import Link from 'next/link';
import { buttonClasses } from '@/components/ui';
import { whatsappLink } from '@/lib/site';

export interface EmptyStateProps {
  title: string;
  body: string;
  action?: { href: string; label: string };
  /** Error states offer the WhatsApp line as well as the retry path. */
  offerWhatsapp?: boolean;
}

/**
 * Every list and detail screen has one of these: a sentence and one action.
 * Used for both "nothing matched" and "the API did not answer".
 */
export function EmptyState({ title, body, action, offerWhatsapp = false }: EmptyStateProps) {
  const wa = offerWhatsapp ? whatsappLink('Hi, the website was not loading — can you help?') : null;

  return (
    <div className="rounded-lg border border-dashed border-line-2 bg-band px-6 py-12 text-center">
      <h2 className="font-mono text-sm font-bold uppercase tracking-[0.1em] text-bone">{title}</h2>
      <p className="mx-auto mt-3 max-w-[48ch] text-sm text-muted">{body}</p>
      {action || wa ? (
        <div className="mt-6 flex flex-wrap items-center justify-center gap-3">
          {action ? (
            <Link href={action.href} className={buttonClasses('primary')}>
              {action.label}
            </Link>
          ) : null}
          {wa ? (
            <a href={wa} className={buttonClasses('ghost')} rel="noopener noreferrer">
              WhatsApp us
            </a>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
