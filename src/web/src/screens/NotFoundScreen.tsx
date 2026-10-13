'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { buttonClass } from '../components/ui/Button';
import { Screen } from '../components/ui/Screen';

// NotFoundScreen is the page for a path the app does not have: vein-api
// sends it, as 404.html, for every such path. It leads home.
export function NotFoundScreen() {
  const { t } = useTranslation();
  return (
    <Screen title={t('notFound.title')}>
      <Link href="/" className={buttonClass('outline', 'self-start')}>
        {t('notFound.home')}
      </Link>
    </Screen>
  );
}
