'use client';

import type { TFunction } from 'i18next';
import Link from 'next/link';
import { useCallback, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSettings, useTracks, useUnits } from '@/lib/api/reference';
import { ApiError } from '@/lib/api/client';
import { useClearRule, useRules, useSetRule, useSetRuleDefaults } from './api';
import type { Rule, RuleName, RuleProfile } from '@/lib/api/types';
import { AdminPage } from '@/components/ui/AdminPage';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { controlClass, labelClass } from '@/components/ui/controls';
import { MenuLink } from '@/components/ui/MenuLink';
import { Notice } from '@/components/ui/Notice';
import { tableClass, TableCard, tdClass, thClass } from '@/components/ui/TableCard';
import { UnitSelect } from '@/components/ui/UnitSelect';
import { hoursOf, RuleForm } from './RuleForm';
import { useQueryParams } from '@/lib/useQueryParams';

const profiles: RuleProfile[] = ['nursing', 'medicine'];

// rowHeadClass is a rule's name, the heading of its row: a cell's look,
// in the weight of a label.
const rowHeadClass = `${tdClass} text-left font-medium`;

// RulesScreen is the rules step of the setup checklist (AC-07): a track's
// rules at a unit (AC-43, AC-44), each with its value, what breaking it
// does, and where it comes from: the track's defaults, the unit itself, or
// a unit above, which may have locked it. Eligibility, overlaps and the
// trade cutoff are always on; the cutoff is set in Settings, which only an
// Org Admin of the root may read. The track and the unit are kept in the
// query string; without them the first track and the root are shown. A
// rule can be changed at the unit unless a unit above locked it. The screen
// owns the change, so a refusal stays shown when the form closes because
// a unit above locked the rule meanwhile; focus goes back to the row's
// Change button when the form closes, or to that refusal.
export function RulesScreen() {
  const { t } = useTranslation();
  const tracks = useTracks();
  const units = useUnits();
  const settings = useSettings();
  const [params, setParams] = useQueryParams(['track', 'unit'] as const);
  // A track or unit the URL names counts only when it is listed, so a stale
  // or edited link opens the first track and the root instead of an error.
  const trackId = tracks.data?.some((tr) => tr.id === params.track)
    ? params.track
    : (tracks.data?.[0]?.id ?? '');
  const rootId = units.data?.[0]?.id ?? '';
  const unitId = units.data?.some((u) => u.id === params.unit) ? params.unit : rootId;
  const rules = useRules(trackId, unitId);
  const setDefaults = useSetRuleDefaults();
  const set = useSetRule();
  const clear = useClearRule();
  // editing is the rule the form changes, at the track and unit shown.
  const [editing, setEditing] = useState<RuleName | null>(null);
  const edited = rules.data?.rules.find((r) => r.rule === editing);
  const formOpen = edited !== undefined && !lockedAbove(edited, unitId);
  const changeError = set.error ?? clear.error;
  const ids = { track: useId(), defaults: useId(), change: useId() };
  const changeId = (rule: RuleName) => `${ids.change}-${rule}`;
  // edit opens the form of rule, or closes it when rule is null, with no
  // refusal left over from before.
  const edit = (rule: RuleName | null) => {
    set.reset();
    clear.reset();
    setEditing(rule);
  };
  // close closes the form and gives focus back to the row's Change button.
  const close = (rule: RuleName) => {
    edit(null);
    document.getElementById(changeId(rule))?.focus();
  };
  // A refusal shown after the form closed takes focus, so it is heard.
  const focusRefusal = useCallback((el: HTMLParagraphElement | null) => {
    el?.focus();
  }, []);
  const unitName = new Map(units.data?.map((u) => [u.id, u.name]));
  const noSettings = settings.error instanceof ApiError && settings.error.code === 'forbidden';
  const cutoff = settings.data
    ? t('rules.value.hours', { hours: settings.data.tradeCutoffHours })
    : settings.isPending
      ? t('app.loading')
      : t('rules.value.inSettings');
  const always = [
    { name: 'eligibility', value: t('rules.value.alwaysOn') },
    { name: 'overlap', value: t('rules.value.alwaysOn') },
    { name: 'cutoff', value: cutoff },
  ];
  return (
    <AdminPage title={t('rules.title')}>
      <p>{t('rules.intro')}</p>
      {(tracks.isPending || units.isPending || rules.isLoading) && (
        <p className="text-muted-foreground">{t('app.loading')}</p>
      )}
      <ErrorMessage error={tracks.error ?? units.error ?? rules.error} />
      {!noSettings && <ErrorMessage error={settings.error} />}
      {tracks.data?.length === 0 && (
        <Notice>
          {t('rules.noTracks')}{' '}
          <Link href="/admin/tracks" className="font-medium text-primary underline">
            {t('rules.addTrackFirst')}
          </Link>
        </Notice>
      )}
      {tracks.data && tracks.data.length > 0 && units.data && (
        <Card>
          <div className="flex flex-col gap-1">
            <label htmlFor={ids.track} className={labelClass}>
              {t('rules.track')}
            </label>
            <select
              id={ids.track}
              value={trackId}
              className={controlClass}
              onChange={(e) => {
                edit(null);
                setParams({ track: e.target.value });
              }}
            >
              {tracks.data.map((tr) => (
                <option key={tr.id} value={tr.id}>
                  {tr.name}
                </option>
              ))}
            </select>
          </div>
          <UnitSelect
            label={t('rules.unit')}
            units={units.data}
            value={unitId}
            onChange={(unit) => {
              edit(null);
              setParams({ unit });
            }}
          />
        </Card>
      )}
      {rules.data && (
        <>
          {/* The defaults belong to the whole track, and the server lets
              them change only at the root. */}
          {unitId === rootId && (
            <Card>
              <div className="flex flex-col gap-1">
                <label htmlFor={ids.defaults} className={labelClass}>
                  {t('rules.defaults')}
                </label>
                <select
                  id={ids.defaults}
                  value={rules.data.defaults}
                  disabled={setDefaults.isPending}
                  className={controlClass}
                  onChange={(e) => {
                    const defaults = profiles.find((p) => p === e.target.value);
                    if (defaults) {
                      setDefaults.mutate({ trackId, defaults });
                    }
                  }}
                >
                  {profiles.map((p) => (
                    <option key={p} value={p}>
                      {t(`rules.profiles.${p}`)}
                    </option>
                  ))}
                </select>
              </div>
              <ErrorMessage error={setDefaults.error} />
            </Card>
          )}
          <TableCard label={t('rules.title')}>
            {/* relative keeps the screen-reader-only words inside the
                scrolling region, so they never widen the page. */}
            <table className={`relative ${tableClass}`}>
              <thead>
                <tr>
                  <th scope="col" className={thClass}>
                    {t('rules.rule')}
                  </th>
                  <th scope="col" className={thClass}>
                    {t('rules.value.title')}
                  </th>
                  <th scope="col" className={thClass}>
                    {t('rules.severity')}
                  </th>
                  <th scope="col" className={thClass}>
                    {t('rules.source.title')}
                  </th>
                  <th scope="col" className={thClass}>
                    <span className="sr-only">{t('rules.actions')}</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {always.map((r) => (
                  <tr key={r.name}>
                    <th scope="row" className={rowHeadClass}>
                      {t(`rules.name.${r.name}`)}
                    </th>
                    <td className={tdClass}>{r.value}</td>
                    <td className={tdClass}>{t('rules.severities.block')}</td>
                    <td className={tdClass}>
                      {r.name === 'cutoff' ? t('rules.source.settings') : t('rules.source.always')}
                    </td>
                    <td className={tdClass} />
                  </tr>
                ))}
                {rules.data.rules.map((r) => (
                  <tr key={r.rule}>
                    <th scope="row" className={rowHeadClass}>
                      {t(`rules.name.${r.rule}`)}
                    </th>
                    <td className={tdClass}>{valueOf(t, r)}</td>
                    <td className={tdClass}>{t(`rules.severities.${r.severity ?? 'toggle'}`)}</td>
                    <td className={tdClass}>
                      {sourceOf(t, r, unitId, rules.data.defaults, unitName)}
                    </td>
                    <td className={tdClass}>
                      {!lockedAbove(r, unitId) && (
                        <Button
                          id={changeId(r.rule)}
                          variant="outline"
                          size="tight"
                          onClick={() => {
                            edit(r.rule);
                          }}
                        >
                          {t('rules.change')}{' '}
                          <span className="sr-only">{t(`rules.name.${r.rule}`)}</span>
                        </Button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </TableCard>
          {edited && formOpen ? (
            <RuleForm
              key={`${trackId} ${unitId} ${edited.rule}`}
              rule={edited}
              error={changeError}
              busy={set.isPending || clear.isPending}
              onSave={(body) => {
                clear.reset();
                set.mutate(
                  { trackId, unitId, rule: edited.rule, body },
                  {
                    onSuccess: () => {
                      close(edited.rule);
                    },
                  },
                );
              }}
              onClear={() => {
                set.reset();
                clear.mutate(
                  { trackId, unitId, rule: edited.rule },
                  {
                    onSuccess: () => {
                      close(edited.rule);
                    },
                  },
                );
              }}
              onCancel={() => {
                close(edited.rule);
              }}
            />
          ) : (
            <ErrorMessage error={changeError} ref={focusRefusal} />
          )}
        </>
      )}
      <MenuLink href="/admin/settings">{t('rules.cutoffLink')}</MenuLink>
    </AdminPage>
  );
}

// lockedAbove reports whether a unit above unitId locked rule r, so it
// cannot be changed at unitId.
function lockedAbove(r: Rule, unitId: string): boolean {
  return r.locked && r.from !== undefined && r.from !== unitId;
}

// valueOf is a rule's value as the table shows it; a limit the API did not
// send is a dash, never a plausible-looking 0.
function valueOf(t: TFunction, r: Pick<Rule, 'rule' | 'limit' | 'quotas' | 'on'>): string {
  switch (r.rule) {
    case 'rest':
    case 'duty':
    case 'week':
      return r.limit === undefined ? t('rules.value.none') : hoursOf(t, r.limit);
    case 'days':
      return r.limit === undefined
        ? t('rules.value.none')
        : t('rules.value.days', { count: r.limit });
    case 'trade_quota':
      return r.limit === undefined
        ? t('rules.value.none')
        : t('rules.value.trades', { count: r.limit });
    case 'type_quota':
      return (r.quotas ?? [])
        .map((q) => t('rules.value.quota', { codes: q.codes.join('+'), max: q.max }))
        .join(', ');
    case 'reason':
    case 'on_top':
      return t(r.on ? 'rules.value.on' : 'rules.value.off');
  }
}

// sourceOf says where the rule at unitId comes from: the track's defaults,
// the unit itself, or a unit above, locked or not; and when the unit's own
// row does not count, because a unit above locked the rule.
function sourceOf(
  t: TFunction,
  r: Rule,
  unitId: string,
  defaults: RuleProfile,
  unitName: Map<string, string>,
): string {
  let text: string;
  if (!r.from) {
    text = t('rules.source.default', { profile: t(`rules.profiles.${defaults}`) });
  } else if (r.from === unitId) {
    text = t(r.locked ? 'rules.source.hereLocked' : 'rules.source.here');
  } else {
    const unit = unitName.get(r.from) ?? r.from;
    text = t(r.locked ? 'rules.source.lockedAt' : 'rules.source.from', { unit });
  }
  return r.own && r.from !== unitId ? `${text} ${t('rules.source.ownUnused')}` : text;
}
