'use client';

import { usePathname } from 'next/navigation';
import { useEffect, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiError } from '../api/client';
import { useOrg } from '../api/queries';
import { applyDefaultLanguage, languages, setLanguage } from '../i18n';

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
  return (
    <div className={`mx-auto flex min-h-screen flex-col px-4 ${wide ? 'max-w-5xl' : 'max-w-md'}`}>
      <header className="flex items-center justify-between gap-2 py-3">
        <span className="truncate font-semibold">{org.data?.name ?? 'Vein'}</span>
        <nav aria-label={t('language.label')} className="flex gap-2 text-sm">
          {languages.map((lng) => (
            <button
              key={lng}
              type="button"
              aria-pressed={i18n.language === lng}
              className="rounded px-2 py-1 aria-pressed:bg-slate-200"
              onClick={() => {
                setLanguage(lng);
              }}
            >
              {t(`language.${lng}`)}
            </button>
          ))}
        </nav>
      </header>
      {notice && (
        <p role="alert" className="mb-4 rounded bg-amber-100 p-3">
          {t(notice)}
        </p>
      )}
      {!notFound && <main className="flex-1">{children}</main>}
    </div>
  );
}
