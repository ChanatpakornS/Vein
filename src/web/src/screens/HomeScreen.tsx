'use client';

import { useTranslation } from 'react-i18next';
import { useOrg } from '../api/queries';

// HomeScreen welcomes the person to the hospital this address names.
export function HomeScreen() {
  const { t } = useTranslation();
  const org = useOrg();
  if (!org.data) {
    return <p>{t('app.loading')}</p>;
  }
  return <h1 className="text-xl font-semibold">{t('home.welcome', { org: org.data.name })}</h1>;
}
