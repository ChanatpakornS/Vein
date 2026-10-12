import type { Metadata } from 'next';
import localFont from 'next/font/local';
import type { ReactNode } from 'react';
import { Frame } from '../src/components/Frame';
import { Providers } from '../src/components/Providers';
import './globals.css';

export const metadata: Metadata = { title: 'Vein' };

// The app's typeface is IBM Plex Sans Thai, served from the export itself
// (font-src 'self'). Its Latin and Thai halves are separate files, so a
// page loads only the half its text uses: theme.css names Latin first,
// and a Thai letter, which the Latin file lacks, falls through to Thai. A
// hospital that wants another typeface changes these (THEMING.md).
const latin = localFont({
  src: [
    { path: './fonts/ibm-plex-sans-thai-latin-400.woff2', weight: '400' },
    { path: './fonts/ibm-plex-sans-thai-latin-500.woff2', weight: '500' },
    { path: './fonts/ibm-plex-sans-thai-latin-600.woff2', weight: '600' },
  ],
  variable: '--font-latin',
  display: 'swap',
  fallback: [],
  adjustFontFallback: false,
});
const thai = localFont({
  src: [
    { path: './fonts/ibm-plex-sans-thai-thai-400.woff2', weight: '400' },
    { path: './fonts/ibm-plex-sans-thai-thai-500.woff2', weight: '500' },
    { path: './fonts/ibm-plex-sans-thai-thai-600.woff2', weight: '600' },
  ],
  variable: '--font-thai',
  display: 'swap',
  fallback: [],
  adjustFontFallback: false,
});

// RootLayout is every page's document. Pages are exported as static HTML
// (next.config.ts), in Thai, the default language (AC-11); the screens
// inside are Client Components that load their data from the API.
export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="th" className={`${latin.variable} ${thai.variable}`}>
      <body>
        <Providers>
          <Frame>{children}</Frame>
        </Providers>
      </body>
    </html>
  );
}
