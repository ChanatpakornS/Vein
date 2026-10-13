'use client';

import { useTranslation } from 'react-i18next';

// NextDay marks a shift that ends on the day after it starts (AC-57). It
// is an element with the marker as its accessible name, which screen
// readers announce, and which the stylesheet shows after the times; it
// adds no text of its own, so the shift's line reads as it did.
export function NextDay() {
  const { t } = useTranslation();
  return (
    <span
      role="img"
      aria-label={t('roster.nextDay')}
      className="ms-1 after:content-[attr(aria-label)]"
    />
  );
}
