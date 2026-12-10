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
        void: 'rgb(var(--void) / <alpha-value>)',
        panel: 'rgb(var(--panel) / <alpha-value>)',
        'panel-2': 'rgb(var(--panel-2) / <alpha-value>)',
        band: 'rgb(var(--band) / <alpha-value>)',
        line: 'rgb(var(--line) / <alpha-value>)',
        'line-2': 'rgb(var(--line-2) / <alpha-value>)',
        accent: 'rgb(var(--accent) / <alpha-value>)',
        'accent-ink': 'rgb(var(--accent-ink) / <alpha-value>)',
        second: 'rgb(var(--second) / <alpha-value>)',
        warn: 'rgb(var(--warn) / <alpha-value>)',
        bone: 'rgb(var(--bone) / <alpha-value>)',
        muted: 'rgb(var(--muted) / <alpha-value>)',
        dim: 'rgb(var(--dim) / <alpha-value>)',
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
