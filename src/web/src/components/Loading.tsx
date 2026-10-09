'use client';

import { useTranslation } from 'react-i18next';

// Loading says a page is on its way, such as while a Suspense boundary waits
// for the query string a static export knows only in the browser.
export function Loading() {
  const { t } = useTranslation();
  return <p>{t('app.loading')}</p>;
}
