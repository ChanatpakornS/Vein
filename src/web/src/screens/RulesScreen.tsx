'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useSettings } from '../api/admin';
import { ApiError } from '../api/client';
import { AdminPage } from '../components/AdminPage';
import { ErrorMessage } from '../components/ErrorMessage';

// A Value is a rule's default: hours, a count, a word, or the trade cutoff,
// which the settings hold.
type Value =
  | { hours: number }
  | { count: number }
  | { text: 'alwaysOn' | 'on' | 'off' | 'typeQuota' }
  | 'cutoff';

type Severity = 'block' | 'override' | 'toggle';

// rules are the rules a new organisation starts with (AC-44): each rule's
// default for Nursing and for Medicine, and what happens when it is broken.
const rules: { rule: string; nursing: Value; medicine: Value; severity: Severity }[] = [
  {
    rule: 'eligibility',
    nursing: { text: 'alwaysOn' },
    medicine: { text: 'alwaysOn' },
    severity: 'block',
  },
  {
    rule: 'overlap',
    nursing: { text: 'alwaysOn' },
    medicine: { text: 'alwaysOn' },
    severity: 'block',
  },
  { rule: 'cutoff', nursing: 'cutoff', medicine: 'cutoff', severity: 'block' },
  { rule: 'rest', nursing: { hours: 11 }, medicine: { hours: 8 }, severity: 'block' },
  { rule: 'duty', nursing: { hours: 12 }, medicine: { hours: 24 }, severity: 'block' },
  { rule: 'week', nursing: { hours: 60 }, medicine: { hours: 80 }, severity: 'override' },
  { rule: 'days', nursing: { count: 7 }, medicine: { count: 7 }, severity: 'block' },
  {
    rule: 'typeQuota',
    nursing: { text: 'typeQuota' },
    medicine: { text: 'typeQuota' },
    severity: 'override',
  },
  { rule: 'tradeQuota', nursing: { count: 4 }, medicine: { count: 4 }, severity: 'override' },
  { rule: 'reason', nursing: { text: 'off' }, medicine: { text: 'off' }, severity: 'toggle' },
  { rule: 'onTop', nursing: { text: 'on' }, medicine: { text: 'on' }, severity: 'toggle' },
];

// RulesScreen is the rules step of the setup checklist (AC-07): the rules a
// new organisation starts with, read-only, the trade cutoff as the settings
// hold it. Editing rules is Plan 7's rule engine; until then the Org Admin
// checks them and marks the step done. Without the settings, which only an
// Org Admin of the root may read, the cutoff points to Settings.
export function RulesScreen() {
  const { t } = useTranslation();
  const settings = useSettings();
  const forbidden = settings.error instanceof ApiError && settings.error.code === 'forbidden';
  const value = (v: Value) => {
    if (v === 'cutoff') {
      if (settings.data) {
        return t('rules.value.hours', { hours: settings.data.tradeCutoffHours });
      }
      return settings.isPending ? t('app.loading') : t('rules.value.inSettings');
    }
    if ('hours' in v) {
      return t('rules.value.hours', { hours: v.hours });
    }
    return 'count' in v ? String(v.count) : t(`rules.value.${v.text}`);
  };
  return (
    <AdminPage title={t('rules.title')}>
      <p>{t('rules.intro')}</p>
      {!forbidden && <ErrorMessage error={settings.error} />}
      <div className="overflow-x-auto">
        <table className="w-full text-left">
          <thead>
            <tr>
              <th scope="col">{t('rules.rule')}</th>
              <th scope="col">{t('rules.nursing')}</th>
              <th scope="col">{t('rules.medicine')}</th>
              <th scope="col">{t('rules.severity')}</th>
            </tr>
          </thead>
          <tbody>
            {rules.map((r) => (
              <tr key={r.rule}>
                <th scope="row" className="font-normal">
                  {t(`rules.name.${r.rule}`)}
                </th>
                <td>{value(r.nursing)}</td>
                <td>{value(r.medicine)}</td>
                <td>{t(`rules.severities.${r.severity}`)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <Link href="/admin/settings" className="self-start underline">
        {t('rules.cutoffLink')}
      </Link>
    </AdminPage>
  );
}
