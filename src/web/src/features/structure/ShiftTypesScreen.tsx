'use client';

import Link from 'next/link';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSaveShiftType } from './api';
import { useShiftTypes, useTracks, useUnits } from '@/lib/api/reference';
import type { ShiftType } from '@/lib/api/types';
import type { Track, Unit } from '@/lib/api/types';
import { AdminPage } from '@/components/ui/AdminPage';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Field } from '@/components/ui/Field';
import { ShiftBadge } from '@/components/ui/ShiftBadge';
import { UnitSelect } from '@/components/ui/UnitSelect';
import { Button } from '@/components/ui/Button';
import { cardClass, cardTitleClass } from '@/components/ui/Card';
import { controlClass, labelClass } from '@/components/ui/controls';
import { Notice } from '@/components/ui/Notice';
import { TableCard, tableClass, tdClass, thClass } from '@/components/ui/TableCard';
import { useFocusOnOpen } from '@/lib/useFocusOnOpen';

// ShiftTypesScreen lists the shift types and defines or changes one: its
// code, label, start time, length, colour, track and an optional unit
// (AC-04). A type may run past midnight, which the list shows. Colours are
// drawn with SVG, since the page's Content-Security-Policy refuses inline
// styles.
export function ShiftTypesScreen() {
  const { t } = useTranslation();
  const types = useShiftTypes();
  const tracks = useTracks();
  const units = useUnits();
  // The form edits the type editingId names, with its values from the list
  // as it is now; a type gone from the list leaves the form adding one.
  const [editingId, setEditingId] = useState<string | null>(null);
  const editing = types.data?.find((st) => st.id === editingId) ?? null;
  // added counts the types added here, so the form starts empty after each.
  const [added, setAdded] = useState(0);
  const trackName = new Map(tracks.data?.map((tr) => [tr.id, tr.name]));
  const unitName = new Map(units.data?.map((u) => [u.id, u.name]));
  return (
    <AdminPage title={t('shiftTypes.title')}>
      {types.isPending && <p className="text-muted-foreground">{t('app.loading')}</p>}
      <ErrorMessage error={types.error ?? tracks.error ?? units.error} />
      <TableCard label={t('shiftTypes.title')}>
        <table className={tableClass}>
          <thead>
            <tr>
              <th scope="col" className={thClass}>
                {t('shiftTypes.code')}
              </th>
              <th scope="col" className={thClass}>
                {t('shiftTypes.label')}
              </th>
              <th scope="col" className={thClass}>
                {t('shiftTypes.hours')}
              </th>
              <th scope="col" className={thClass}>
                {t('shiftTypes.track')}
              </th>
              <th scope="col" className={thClass}>
                {t('shiftTypes.unit')}
              </th>
              <th scope="col" className={thClass}>
                <span className="sr-only">{t('shiftTypes.actions')}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {types.data?.map((st) => (
              <tr key={st.id}>
                <td className={tdClass}>
                  <ShiftBadge type={st} />
                </td>
                <td className={tdClass}>{st.label}</td>
                <td className={`${tdClass} tabular-nums`}>
                  {st.start}–{endOf(st)}
                  {crossesMidnight(st) && ` ${t('shiftTypes.nextDay')}`}
                </td>
                <td className={tdClass}>{trackName.get(st.trackId)}</td>
                <td className={tdClass}>
                  {st.unitId ? unitName.get(st.unitId) : t('shiftTypes.everywhere')}
                </td>
                <td className={tdClass}>
                  <Button
                    variant="outline"
                    size="tight"
                    onClick={() => {
                      setEditingId(st.id ?? null);
                    }}
                  >
                    {t('shiftTypes.edit', { code: st.code })}
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </TableCard>
      {tracks.data?.length === 0 && (
        <Notice>
          {t('shiftTypes.noTracks')}{' '}
          <Link href="/admin/tracks" className="font-medium text-primary underline">
            {t('shiftTypes.addTrackFirst')}
          </Link>
        </Notice>
      )}
      {tracks.data && tracks.data.length > 0 && units.data && (
        <ShiftTypeForm
          key={editing?.id ?? `new-${String(added)}`}
          type={editing}
          tracks={tracks.data}
          units={units.data}
          onDone={() => {
            if (!editing) {
              setAdded((n) => n + 1);
            }
            setEditingId(null);
          }}
        />
      )}
    </AdminPage>
  );
}

function minutesOf(clock: string): number {
  const [h = 0, m = 0] = clock.split(':').map(Number);
  return h * 60 + m;
}

// endOf is the local time the shift ends.
export function endOf(st: ShiftType): string {
  const end = (minutesOf(st.start) + st.lengthMinutes) % 1440;
  return `${String(Math.floor(end / 60)).padStart(2, '0')}:${String(end % 60).padStart(2, '0')}`;
}

export function crossesMidnight(st: ShiftType): boolean {
  return minutesOf(st.start) + st.lengthMinutes > 1440;
}

function ShiftTypeForm(props: {
  type: ShiftType | null;
  tracks: Track[];
  units: Unit[];
  onDone: () => void;
}) {
  const { t } = useTranslation();
  const save = useSaveShiftType();
  const [form, setForm] = useState<ShiftType>(
    props.type ?? {
      code: '',
      label: '',
      start: '07:00',
      lengthMinutes: 480,
      colour: '#3b82f6',
      trackId: props.tracks[0]?.id ?? '',
    },
  );
  const heading = useFocusOnOpen<HTMLHeadingElement>(props.type !== null);
  const ids = { start: useId(), length: useId(), colour: useId(), track: useId() };
  const set = (change: Partial<ShiftType>) => {
    setForm((f) => ({ ...f, ...change }));
  };
  return (
    <form
      className={cardClass}
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate(form, { onSuccess: props.onDone });
      }}
    >
      <h2 ref={heading} tabIndex={-1} className={cardTitleClass}>
        {props.type ? t('shiftTypes.editTitle', { code: props.type.code }) : t('shiftTypes.add')}
      </h2>
      <Field
        label={t('shiftTypes.code')}
        value={form.code}
        onChange={(code) => {
          set({ code });
        }}
        autoComplete="off"
      />
      <Field
        label={t('shiftTypes.label')}
        value={form.label}
        onChange={(label) => {
          set({ label });
        }}
        autoComplete="off"
      />
      <div className="flex flex-col gap-1">
        <label htmlFor={ids.start} className={labelClass}>
          {t('shiftTypes.start')}
        </label>
        <input
          id={ids.start}
          type="time"
          required
          value={form.start}
          className={`${controlClass} w-40 tabular-nums`}
          onChange={(e) => {
            set({ start: e.target.value });
          }}
        />
      </div>
      <div className="flex flex-col gap-1">
        <label htmlFor={ids.length} className={labelClass}>
          {t('shiftTypes.length')}
        </label>
        <input
          id={ids.length}
          type="number"
          min={1}
          max={1440}
          required
          value={Number.isNaN(form.lengthMinutes) ? '' : form.lengthMinutes}
          className={`${controlClass} w-32 tabular-nums`}
          onChange={(e) => {
            set({ lengthMinutes: e.target.valueAsNumber });
          }}
        />
      </div>
      <div className="flex flex-col gap-1">
        <label htmlFor={ids.colour} className={labelClass}>
          {t('shiftTypes.colour')}
        </label>
        <input
          id={ids.colour}
          type="color"
          value={form.colour}
          className="min-h-11 w-16 rounded-control border border-input bg-surface p-1"
          onChange={(e) => {
            set({ colour: e.target.value });
          }}
        />
      </div>
      <div className="flex flex-col gap-1">
        <label htmlFor={ids.track} className={labelClass}>
          {t('shiftTypes.track')}
        </label>
        <select
          id={ids.track}
          value={form.trackId}
          className={controlClass}
          onChange={(e) => {
            set({ trackId: e.target.value });
          }}
        >
          {props.tracks.map((tr) => (
            <option key={tr.id} value={tr.id}>
              {tr.name}
            </option>
          ))}
        </select>
      </div>
      <UnitSelect
        label={t('shiftTypes.unit')}
        units={props.units}
        value={form.unitId ?? ''}
        none={t('shiftTypes.everywhere')}
        onChange={(unitId) => {
          setForm((f) => {
            const next = { ...f };
            delete next.unitId;
            return unitId ? { ...next, unitId } : next;
          });
        }}
      />
      <ErrorMessage error={save.error} />
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={save.isPending}>
          {t('shiftTypes.save')}
        </Button>
        {props.type && (
          <Button variant="outline" onClick={props.onDone}>
            {t('shiftTypes.cancel')}
          </Button>
        )}
      </div>
    </form>
  );
}
