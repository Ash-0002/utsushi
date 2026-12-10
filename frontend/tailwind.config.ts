import type { Config } from 'tailwindcss';

/**
 * The Layer Lines tokens from src/styles/tokens.css, mirrored.
 * Every value here is a var() reference, so the CSS file stays authoritative.
 */
const config: Config = {
  content: ['./src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        void: 'var(--void)',
        panel: 'var(--panel)',
        'panel-2': 'var(--panel-2)',
        band: 'var(--band)',
        line: 'var(--line)',
        'line-2': 'var(--line-2)',
        accent: 'var(--accent)',
        'accent-ink': 'var(--accent-ink)',
        second: 'var(--second)',
        bone: 'var(--bone)',
        muted: 'var(--muted)',
        dim: 'var(--dim)',
      },
      borderColor: {
        DEFAULT: 'var(--line)',
      },
      borderRadius: {
        DEFAULT: 'var(--radius)',
        lg: 'var(--radius-lg)',
      },
      fontFamily: {
        sans: ['var(--font-inter)', 'ui-sans-serif', 'system-ui', 'sans-serif'],
        mono: ['var(--font-mono)', 'ui-monospace', 'monospace'],
      },
      fontSize: {
        '2xs': ['10px', { lineHeight: '1.2', letterSpacing: '0.08em' }],
        display: ['clamp(2.25rem, 7vw, 4.25rem)', { lineHeight: '1.02', letterSpacing: '-0.025em' }],
      },
      maxWidth: {
        container: 'var(--container)',
      },
      transitionDuration: {
        DEFAULT: '180ms',
      },
      transitionTimingFunction: {
        DEFAULT: 'var(--ease)',
      },
      minHeight: {
        tap: '44px',
      },
    },
  },
  plugins: [],
};

export default config;
