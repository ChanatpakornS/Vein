'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';

// NotFoundScreen is the page for a path the app does not have: vein-api
// sends it, as 404.html, for every such path.
export function NotFoundScreen() {
  const { t } = useTranslation();
  return (
    <section className="flex flex-col gap-4">
      <h1 className="text-xl font-semibold">{t('notFound.title')}</h1>
      <Link href="/" className="underline">
        {t('notFound.home')}
      </Link>
    </section>
  );
}
