'use client';

import { useTranslation } from 'react-i18next';
import { useOrg } from '../api/queries';

// HomeScreen welcomes the person to the hospital this address names. If
// the hospital cannot be loaded, Frame says why, and the screen is empty.
export function HomeScreen() {
  const { t } = useTranslation();
  const org = useOrg();
  if (org.isPending) {
    return <p>{t('app.loading')}</p>;
  }
  if (org.isError) {
    return null;
  }
  return <h1 className="text-xl font-semibold">{t('home.welcome', { org: org.data.name })}</h1>;
}
