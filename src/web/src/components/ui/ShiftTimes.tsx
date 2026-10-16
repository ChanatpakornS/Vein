'use client';

import { useTranslation } from 'react-i18next';
import { dateAt, formatTime } from '@/lib/i18n/format';
import { NextDay } from './NextDay';

// ShiftTimes shows when a shift starts and ends, 24-hour, in the
// organisation's time zone, never the browser's (AC-57), marking an end on
// the next day.
export function ShiftTimes({
  shift,
  zone,
}: {
  shift: { date: string; startsAt: string; endsAt: string };
  zone: string;
}) {
  const { i18n } = useTranslation();
  const lng = i18n.language;
  return (
    <span>
      {formatTime(shift.startsAt, zone, lng)}–{formatTime(shift.endsAt, zone, lng)}
      {dateAt(shift.endsAt, zone) !== shift.date && <NextDay />}
    </span>
  );
}
