'use client';

import { useEffect, useRef, useState } from 'react';
import { cn } from '@/lib/cn';
import { cartCount, readCart, subscribeCart } from '@/lib/cart';

/**
 * The only stateful thing in the header. The count is read from localStorage
 * after mount — never during render — so the server HTML and the first client
 * paint agree.
 */
export function CartCount() {
  const [count, setCount] = useState(0);
  const [bumped, setBumped] = useState(false);
  const mounted = useRef(false);

  useEffect(() => {
    setCount(cartCount(readCart()));
    mounted.current = true;
    return subscribeCart((cart) => setCount(cartCount(cart)));
  }, []);

  useEffect(() => {
    if (!mounted.current || count === 0) return;
    setBumped(true);
    const timer = window.setTimeout(() => setBumped(false), 240);
    return () => window.clearTimeout(timer);
  }, [count]);

  if (count === 0) return null;

  return (
    <span
      className={cn(
        'inline-block font-mono text-xs font-bold text-accent transition-transform duration-[180ms]',
        bumped && 'scale-[1.35]',
      )}
    >
      [{count}]
    </span>
  );
}
