/**
 * The Utsushi seal: the kanji 写 ("to copy") knocked out of a stamp.
 *
 * The knockout is `fill-rule="evenodd"` on a single path, so the kanji shows
 * whatever sits behind the mark rather than being painted on. That is what
 * keeps it legible at 16px, where a stroked kanji turns to mush.
 *
 * Both components colour themselves from the theme tokens, so a palette swap
 * in tokens.css carries the logo with it. The copies that cannot do that —
 * the favicon and the Apple touch icon — are static files under src/app/ and
 * carry the Paper Grid hexes directly; change those by hand if the palette
 * changes again.
 */

const MARK_PATH =
  'M10 1H54A9 9 0 0 1 63 10V54A9 9 0 0 1 54 63H10A9 9 0 0 1 1 54V10A9 9 0 0 1 10 1ZM10.00 37.53V43.96H37.13C36.74 45.56 36.25 46.52 35.72 46.96C35.05 47.49 34.37 47.59 33.35 47.59C31.95 47.59 28.71 47.59 25.62 47.30C26.92 49.13 27.89 51.94 27.99 53.92C31.08 54.02 34.18 54.02 36.06 53.82C38.43 53.58 40.07 53.05 41.62 51.36C42.78 50.15 43.65 47.92 44.38 43.96H54.00V37.53H45.25L45.78 31.53C45.93 30.61 46.02 28.68 46.02 28.68H26.10L26.73 25.54H44.23V19.54H27.79L28.28 16.54L27.75 16.50H46.17V22.44H53.52V10.02H10.58V22.44H17.59V16.50H21.17C20.25 22.83 18.75 30.57 17.45 35.55L24.55 36.08L24.84 34.77H38.53L38.24 37.53Z';

const LETTERS_PATH =
  'M16.44 40.55Q10.58 40.55 7.26 37.34Q3.95 34.14 3.95 28.6V0H10.85V28.55Q10.85 31.4 12.27 32.99Q13.7 34.58 16.44 34.58Q19.12 34.58 20.58 32.99Q22.03 31.4 22.03 28.55V0H28.93V28.6Q28.93 34.14 25.64 37.34Q22.36 40.55 16.44 40.55ZM51.34 40V6.36H40.88V0H68.71V6.36H58.25V40ZM93.26 40.55Q89.15 40.55 86.14 39.18Q83.12 37.81 81.51 35.26Q79.89 32.71 79.84 29.26H86.68Q86.68 31.73 88.47 33.12Q90.25 34.52 93.32 34.52Q96.27 34.52 97.95 33.15Q99.62 31.78 99.62 29.37Q99.62 27.34 98.44 25.84Q97.26 24.33 95.07 23.78L90.47 22.52Q85.75 21.32 83.21 18.19Q80.66 15.07 80.66 10.63Q80.66 7.23 82.19 4.71Q83.73 2.19 86.55 0.82Q89.37 -0.55 93.21 -0.55Q99.01 -0.55 102.41 2.44Q105.81 5.42 105.86 10.47H99.01Q99.01 8.11 97.48 6.77Q95.95 5.42 93.15 5.42Q90.47 5.42 88.99 6.68Q87.51 7.95 87.51 10.25Q87.51 12.33 88.63 13.78Q89.75 15.23 91.89 15.84L96.66 17.15Q101.42 18.36 103.95 21.45Q106.47 24.55 106.47 29.1Q106.47 32.49 104.82 35.1Q103.18 37.7 100.22 39.12Q97.26 40.55 93.26 40.55ZM131.51 40.55Q125.64 40.55 122.33 37.34Q119.01 34.14 119.01 28.6V0H125.92V28.55Q125.92 31.4 127.34 32.99Q128.77 34.58 131.51 34.58Q134.19 34.58 135.64 32.99Q137.1 31.4 137.1 28.55V0H144V28.6Q144 34.14 140.71 37.34Q137.42 40.55 131.51 40.55ZM169.97 40.55Q165.86 40.55 162.85 39.18Q159.84 37.81 158.22 35.26Q156.6 32.71 156.55 29.26H163.4Q163.4 31.73 165.18 33.12Q166.96 34.52 170.03 34.52Q172.99 34.52 174.66 33.15Q176.33 31.78 176.33 29.37Q176.33 27.34 175.15 25.84Q173.97 24.33 171.78 23.78L167.18 22.52Q162.47 21.32 159.92 18.19Q157.37 15.07 157.37 10.63Q157.37 7.23 158.9 4.71Q160.44 2.19 163.26 0.82Q166.08 -0.55 169.92 -0.55Q175.73 -0.55 179.12 2.44Q182.52 5.42 182.58 10.47H175.73Q175.73 8.11 174.19 6.77Q172.66 5.42 169.86 5.42Q167.18 5.42 165.7 6.68Q164.22 7.95 164.22 10.25Q164.22 12.33 165.34 13.78Q166.47 15.23 168.6 15.84L173.37 17.15Q178.14 18.36 180.66 21.45Q183.18 24.55 183.18 29.1Q183.18 32.49 181.53 35.1Q179.89 37.7 176.93 39.12Q173.97 40.55 169.97 40.55ZM196 40V0H202.85V16.05H213.59V0H220.44V40H213.59V22.41H202.85V40ZM235.07 40V33.97H243.12V6.03H235.07V0H258.08V6.03H250.03V33.97H258.08V40Z';

/** The seal alone. Square, for avatars, stickers and tight spaces. */
export function UtsushiMark({ className }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 64 64"
      className={className}
      role="img"
      aria-label="Utsushi"
      xmlns="http://www.w3.org/2000/svg"
    >
      <path className="fill-accent" fillRule="evenodd" d={MARK_PATH} />
    </svg>
  );
}

/** Seal, wordmark and the cursor underscore: the full lockup. */
export function UtsushiWordmark({
  className,
  title = 'Utsushi',
}: {
  className?: string;
  title?: string;
}) {
  return (
    <svg
      viewBox="0 0 378 64"
      className={className}
      role="img"
      aria-label={title}
      xmlns="http://www.w3.org/2000/svg"
    >
      <path className="fill-accent" fillRule="evenodd" d={MARK_PATH} />
      <path className="fill-bone" transform="translate(84,14)" d={LETTERS_PATH} />
      <rect className="fill-accent" x="354" y="46" width="24" height="8" rx="1" />
    </svg>
  );
}
