import type { Metadata } from 'next';
import type { ReactNode } from 'react';
import { Frame } from '../src/components/Frame';
import { Providers } from '../src/components/Providers';
import './globals.css';

export const metadata: Metadata = { title: 'Vein' };

// RootLayout is every page's document. Pages are exported as static HTML
// (next.config.ts), in Thai, the default language (AC-11); the screens
// inside are Client Components that load their data from the API.
export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="th">
      <body>
        <Providers>
          <Frame>{children}</Frame>
        </Providers>
      </body>
    </html>
  );
}
