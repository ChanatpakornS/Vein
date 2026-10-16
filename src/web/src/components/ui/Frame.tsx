'use client';

import { usePathname } from 'next/navigation';
import { useEffect, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiError } from '@/lib/api/client';
import { useOrg } from '@/lib/api/queries';
import { applyDefaultLanguage, languages, setLanguage } from '@/lib/i18n';

// Frame is every screen's frame: the hospital's name and the language
// choice above the screen, and a notice when no hospital uses this address
// or Vein cannot be reached. At an address no hospital uses, the notice is
// the whole page. The app speaks the hospital's default language until
// this browser picks one (AC-08).
// It fits a 360 px screen (AC-12); the setup screens under /admin and the
// roster, with their tables, may use a wider one.
export function Frame({ children }: { children: ReactNode }) {
  const { t, i18n } = useTranslation();
  const org = useOrg();
  const path = usePathname();
  const wide = path.startsWith('/admin') || path.startsWith('/roster');
  const notFound = org.error instanceof ApiError && org.error.code === 'not_found';
  const notice = org.isError ? (notFound ? 'org.notFound' : 'org.unavailable') : null;
  const defaultLanguage = org.data?.defaultLanguage;
  useEffect(() => {
    if (defaultLanguage) {
      applyDefaultLanguage(defaultLanguage);
    }
  }, [defaultLanguage]);
  const width = `mx-auto w-full px-4 ${wide ? 'max-w-5xl' : 'max-w-xl'}`;
  return (
    <div className="flex min-h-dvh flex-col">
      <header className="border-b border-border bg-surface">
        <div className={`${width} flex items-center justify-between gap-3 py-2`}>
          <span className="min-w-0 truncate font-semibold">{org.data?.name ?? 'Vein'}</span>
          <nav
            aria-label={t('language.label')}
            className="flex shrink-0 rounded-control border border-border bg-muted p-0.5 text-sm"
          >
            {languages.map((lng) => (
              <button
                key={lng}
                type="button"
                aria-pressed={i18n.language === lng}
                className="min-h-10 rounded-[calc(var(--radius-control)-2px)] px-3 text-muted-foreground aria-pressed:bg-surface aria-pressed:font-medium aria-pressed:text-foreground aria-pressed:shadow-card"
                onClick={() => {
                  setLanguage(lng);
                }}
              >
                {t(`language.${lng}`)}
              </button>
            ))}
          </nav>
        </div>
      </header>
      <div className={`${width} flex flex-1 flex-col gap-4 pt-5 pb-10`}>
        {notice && (
          <p role="alert" className="rounded-control bg-warning-soft px-4 py-3 text-warning">
            {t(notice)}
          </p>
        )}
        {!notFound && <main className="flex-1">{children}</main>}
      </div>
    </div>
  );
}
