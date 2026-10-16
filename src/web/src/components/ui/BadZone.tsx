'use client';

import { useTranslation } from 'react-i18next';
import { FieldError } from './FieldError';

// BadZone says that the hospital's time zone, zone, cannot be read by this
// browser, in place of the dates and times that need it.
export function BadZone(props: { zone: string }) {
  const { t } = useTranslation();
  return <FieldError>{t('app.badZone', { zone: props.zone })}</FieldError>;
}
