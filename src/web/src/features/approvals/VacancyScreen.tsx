'use client';

import { useRouter } from 'next/navigation';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useTracks, useUnits } from '@/lib/api/reference';
import { useSession } from '@/lib/api/queries';
import { holdsAt } from '@/lib/api/permissions';
import { usePostVacancy } from './api';
import { unitPath } from '@/lib/api/reference';
import { veinLink } from '@/lib/api/veins';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { UnitSelect } from '@/components/ui/UnitSelect';
import { Button } from '@/components/ui/Button';
import { cardClass } from '@/components/ui/Card';
import { controlClass, labelClass } from '@/components/ui/controls';
import { Screen } from '@/components/ui/Screen';
import { useFocusOnError } from '@/lib/useFocusOnError';

// VacancyScreen posts an unassigned shift (AC-32): a unit where the person
// may post one, its date, a shift type that applies there, and its minimum
// rank, by default the lowest of the type's track. It is listed open, for
// eligible people to request; an approver's approval of a request is the
// pick. What is missing is asked for without asking the API; posted, it
// opens the shift. It waits for the session to know where the person may
// post.
export function VacancyScreen() {
  const { t } = useTranslation();
  const router = useRouter();
  const session = useSession();
  const units = useUnits();
  const types = useShiftTypes();
  const tracks = useTracks();
  const post = usePostVacancy();
  const [unitId, setUnitId] = useState('');
  const [date, setDate] = useState('');
  const [typeId, setTypeId] = useState('');
  const [rankId, setRankId] = useState('');
  const [missing, setMissing] = useState(false);
  const ids = { date: useId(), type: useId(), rank: useId(), missing: useId() };
  const unitField = useRef<HTMLSelectElement>(null);
  const dateField = useRef<HTMLInputElement>(null);
  const typeField = useRef<HTMLSelectElement>(null);
  const alert = useRef<HTMLParagraphElement>(null);
  useFocusOnError(post.error, () => alert.current);
  const all = units.data ?? [];
  const postable = all.filter((u) => holdsAt(session.data, 'vacancy.post', unitPath(all, u.id)));
  // here are the chosen unit and the units above it, where a shift type
  // applies to its shifts.
  const here = new Set(unitPath(all, unitId).map((u) => u.id));
  const typesHere = unitId
    ? (types.data ?? []).filter((st) => !st.unitId || here.has(st.unitId))
    : [];
  const type = typesHere.find((st) => st.id === typeId);
  const ranks = [...(tracks.data?.find((tr) => tr.id === type?.trackId)?.ranks ?? [])].sort(
    (a, b) => a.level - b.level,
  );
  // gaps are the fields the missing-fields alert names, each marked
  // invalid and described by it.
  const gaps = {
    unit: missing && unitId === '',
    date: missing && date === '',
    type: missing && !type,
  };
  const gap = (empty: boolean) =>
    empty ? { 'aria-invalid': true, 'aria-describedby': ids.missing } : {};
  const error = session.error ?? units.error ?? types.error ?? tracks.error;
  const loading = !error && (session.isPending || units.isPending || types.isPending);
  return (
    <Screen back={{ href: '/approvals', label: t('vacancy.back') }} title={t('vacancy.title')}>
      <ErrorMessage error={error} />
      {loading && (
        <p role="status" className="text-muted-foreground">
          {t('app.loading')}
        </p>
      )}
      {!loading && !error && postable.length === 0 && (
        <p className="text-muted-foreground">{t('vacancy.nowhere')}</p>
      )}
      {!loading && postable.length > 0 && (
        <form
          className={cardClass}
          onSubmit={(e) => {
            e.preventDefault();
            if (post.isPending) {
              return;
            }
            if (unitId === '' || date === '' || !type) {
              setMissing(true);
              (unitId === '' ? unitField : date === '' ? dateField : typeField).current?.focus();
              return;
            }
            setMissing(false);
            post.mutate(
              { unitId, date, shiftTypeId: typeId, ...(rankId ? { minRankId: rankId } : {}) },
              {
                onSuccess: (posted) => {
                  router.push(veinLink(posted.shift.id));
                },
              },
            );
          }}
        >
          <UnitSelect
            label={t('vacancy.unit')}
            units={postable}
            value={unitId}
            onChange={(id) => {
              setUnitId(id);
              setTypeId('');
              setRankId('');
            }}
            none={t('vacancy.chooseUnit')}
            ref={unitField}
            invalid={gaps.unit}
            {...(gaps.unit ? { describedBy: ids.missing } : {})}
          />
          <div className="flex flex-col gap-1">
            <label htmlFor={ids.date} className={labelClass}>
              {t('vacancy.date')}
            </label>
            <input
              id={ids.date}
              ref={dateField}
              type="date"
              {...gap(gaps.date)}
              value={date}
              onChange={(e) => {
                setDate(e.target.value);
              }}
              className={controlClass}
            />
          </div>
          <div className="flex flex-col gap-1">
            <label htmlFor={ids.type} className={labelClass}>
              {t('vacancy.type')}
            </label>
            <select
              id={ids.type}
              ref={typeField}
              value={type ? typeId : ''}
              {...gap(gaps.type)}
              onChange={(e) => {
                setTypeId(e.target.value);
                setRankId('');
              }}
              className={controlClass}
            >
              <option value="">{t('vacancy.chooseType')}</option>
              {typesHere.map((st) => (
                <option key={st.id} value={st.id}>
                  {st.code} {st.label}
                </option>
              ))}
            </select>
          </div>
          <div className="flex flex-col gap-1">
            <label htmlFor={ids.rank} className={labelClass}>
              {t('vacancy.minRank')}
            </label>
            <select
              id={ids.rank}
              value={rankId}
              onChange={(e) => {
                setRankId(e.target.value);
              }}
              className={controlClass}
            >
              <option value="">
                {ranks[0]
                  ? t('vacancy.lowestRank', { rank: ranks[0].name })
                  : t('vacancy.lowestRankOfType')}
              </option>
              {ranks.slice(1).map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
          </div>
          {missing && (
            <p id={ids.missing} role="alert" className="font-medium text-danger">
              {t('vacancy.missing')}
            </p>
          )}
          <ErrorMessage error={post.error} ref={alert} />
          <Button type="submit" disabled={post.isPending} className="self-start">
            {t('vacancy.post')}
          </Button>
        </form>
      )}
    </Screen>
  );
}
