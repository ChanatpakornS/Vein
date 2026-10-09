'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useTracks, type ShiftType, type Track } from '../api/admin';
import {
  useRemoveShift,
  useSaveShift,
  type Roster,
  type RosterPerson,
  type Shift,
} from '../api/roster';
import { ErrorMessage } from '../components/ErrorMessage';
import { useFocusOnOpen } from '../components/useFocusOnOpen';
import { dateAt, dateOf, daysIn, formatDate, formatTime } from '../i18n/format';

// ShiftEditor is a Roster Manager's view of one person's day on a roster
// (AC-14): the shifts they hold that day with their times and minimum rank
// (AC-15), each of which can be changed or removed, and a way to add one.
// typesHere are the shift types that apply at the roster's unit; a person
// with none of their track is told so, as is one who is not a member of the
// unit, rather than offered a form the API would refuse. It loads the
// tracks, for their ranks, only once a day is picked.
export function ShiftEditor({
  roster,
  person,
  date,
  types,
  typesHere,
  onClose,
}: {
  roster: Roster;
  person: RosterPerson;
  date: string;
  types: ShiftType[];
  typesHere: ShiftType[];
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const headingId = useId();
  const heading = useFocusOnOpen<HTMLHeadingElement>();
  const tracks = useTracks();
  const remove = useRemoveShift();
  // form is the shift being changed, 'new' while one is added, or null.
  const [form, setForm] = useState<Shift | 'new' | null>(null);
  const open = (next: Shift | 'new') => {
    // An earlier refusal to remove is about a shift this form is not.
    remove.reset();
    setForm(next);
  };
  const typeOf = new Map(types.map((st) => [st.id, st]));
  const rankOf = new Map(tracks.data?.flatMap((tr) => tr.ranks.map((r) => [r.id, r.name])));
  const held = roster.shifts.filter((s) => s.holderId === person.id && s.date === date);
  const own = typesHere.filter((st) => st.trackId === person.trackId);
  const zone = roster.timeZone;
  return (
    <section
      aria-labelledby={headingId}
      className="flex flex-col gap-2 rounded border border-slate-300 p-3"
    >
      <h2 id={headingId} ref={heading} tabIndex={-1} className="font-semibold">
        {t('roster.editorTitle', { name: person.name, date: formatDate(date, lng) })}
      </h2>
      <ErrorMessage error={tracks.error} />
      {tracks.isPending && <p>{t('app.loading')}</p>}
      {tracks.data && (
        <>
          {held.length === 0 ? (
            <p>{t('roster.noShifts')}</p>
          ) : (
            <ul className="flex flex-col gap-1">
              {held.map((s) => {
                const code = typeOf.get(s.shiftTypeId)?.code ?? '?';
                const end = formatTime(s.endsAt, zone, lng);
                return (
                  <li key={s.id} className="flex flex-wrap items-center gap-2">
                    <span>
                      {t('roster.heldShift', {
                        code,
                        label: typeOf.get(s.shiftTypeId)?.label ?? '',
                        start: formatTime(s.startsAt, zone, lng),
                        end:
                          dateAt(s.endsAt, zone) !== s.date ? `${end} ${t('roster.nextDay')}` : end,
                        rank: rankOf.get(s.minRankId) ?? '?',
                      })}
                      {s.traded && ` ${t('roster.traded')}`}
                    </span>
                    <button
                      type="button"
                      className="underline"
                      onClick={() => {
                        open(s);
                      }}
                    >
                      {t('roster.change', { code })}
                    </button>
                    <button
                      type="button"
                      className="underline disabled:opacity-50"
                      disabled={remove.isPending}
                      onClick={() => {
                        remove.mutate(s.id);
                      }}
                    >
                      {t('roster.remove', { code })}
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
          <ErrorMessage error={remove.error} />
          {form === null &&
            (!person.member ? (
              <p>{t('roster.notMember', { name: person.name })}</p>
            ) : own.length === 0 ? (
              <p>{t('roster.noTypes')}</p>
            ) : (
              <button
                type="button"
                className="self-start rounded border border-slate-400 px-3 py-1"
                onClick={() => {
                  open('new');
                }}
              >
                {t('roster.add')}
              </button>
            ))}
          {form !== null && (
            <ShiftForm
              key={form === 'new' ? 'new' : form.id}
              roster={roster}
              person={person}
              date={date}
              shift={form === 'new' ? null : form}
              typesHere={typesHere}
              tracks={tracks.data}
              onDone={() => {
                setForm(null);
              }}
            />
          )}
        </>
      )}
      <button type="button" className="self-start underline" onClick={onClose}>
        {t('roster.close')}
      </button>
    </section>
  );
}

// ShiftForm adds a shift for person on date, or changes shift: its day,
// its holder, its type and its minimum rank, the holder's own when left as
// it is (AC-15). A holder who is not a member of the unit, or has no type
// of their track here, is told why instead of offered Save.
function ShiftForm({
  roster,
  person,
  date,
  shift,
  typesHere,
  tracks,
  onDone,
}: {
  roster: Roster;
  person: RosterPerson;
  date: string;
  shift: Shift | null;
  typesHere: ShiftType[];
  tracks: Track[];
  onDone: () => void;
}) {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const save = useSaveShift();
  const ids = { day: useId(), type: useId(), holder: useId(), rank: useId() };
  const [day, setDay] = useState(shift?.date ?? date);
  const [holderId, setHolderId] = useState(shift?.holderId ?? person.id);
  const [typeId, setTypeId] = useState(shift?.shiftTypeId ?? '');
  // minRankId is '' for the holder's own rank.
  const [minRankId, setMinRankId] = useState(
    shift && shift.minRankId !== roster.people.find((p) => p.id === shift.holderId)?.rankId
      ? shift.minRankId
      : '',
  );
  const holder = roster.people.find((p) => p.id === holderId) ?? person;
  const own = typesHere.filter((st) => st.trackId === holder.trackId);
  const chosenType = own.some((st) => st.id === typeId) ? typeId : (own[0]?.id ?? '');
  const ranks = tracks.find((tr) => tr.id === holder.trackId)?.ranks ?? [];
  const chosenRank = ranks.some((r) => r.id === minRankId) ? minRankId : '';
  const holderRank = ranks.find((r) => r.id === holder.rankId)?.name ?? '';
  const people = roster.people.filter((p) => p.member || p.id === holderId);
  const days = Array.from({ length: daysIn(roster.month) }, (_, i) => dateOf(roster.month, i + 1));
  // change forgets the outcome of the last save once a field changes.
  const change = (set: (value: string) => void) => (value: string) => {
    set(value);
    if (save.isError) {
      save.reset();
    }
  };
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate(
          {
            ...(shift ? { id: shift.id } : {}),
            unitId: roster.unitId,
            month: roster.month,
            body: {
              date: day,
              shiftTypeId: chosenType,
              holderId,
              ...(chosenRank ? { minRankId: chosenRank } : {}),
            },
          },
          { onSuccess: onDone },
        );
      }}
    >
      <h3 className="font-medium">{t(shift ? 'roster.changeTitle' : 'roster.addTitle')}</h3>
      <label htmlFor={ids.day}>{t('roster.day')}</label>
      <select
        id={ids.day}
        value={day}
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          change(setDay)(e.target.value);
        }}
      >
        {days.map((d) => (
          <option key={d} value={d}>
            {formatDate(d, lng)}
          </option>
        ))}
      </select>
      <label htmlFor={ids.holder}>{t('roster.holder')}</label>
      <select
        id={ids.holder}
        value={holderId}
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          change(setHolderId)(e.target.value);
        }}
      >
        {people.map((p) => (
          <option key={p.id} value={p.id}>
            {p.name}
          </option>
        ))}
      </select>
      {!holder.member ? (
        <p>{t('roster.notMember', { name: holder.name })}</p>
      ) : own.length === 0 ? (
        <p>{t('roster.noTypes')}</p>
      ) : (
        <>
          <label htmlFor={ids.type}>{t('roster.type')}</label>
          <select
            id={ids.type}
            value={chosenType}
            className="rounded border border-slate-400 px-3 py-2"
            onChange={(e) => {
              change(setTypeId)(e.target.value);
            }}
          >
            {own.map((st) => (
              <option key={st.id} value={st.id}>
                {`${st.code} ${st.label}`}
              </option>
            ))}
          </select>
          <label htmlFor={ids.rank}>{t('roster.minRank')}</label>
          <select
            id={ids.rank}
            value={chosenRank}
            className="rounded border border-slate-400 px-3 py-2"
            onChange={(e) => {
              change(setMinRankId)(e.target.value);
            }}
          >
            <option value="">{t('roster.holderRank', { rank: holderRank })}</option>
            {ranks.map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
              </option>
            ))}
          </select>
          <ErrorMessage error={save.error} />
          <button
            type="submit"
            disabled={save.isPending}
            className="self-start rounded bg-slate-800 px-4 py-2 text-white disabled:opacity-50"
          >
            {t('roster.save')}
          </button>
        </>
      )}
      <button type="button" className="self-start underline" onClick={onDone}>
        {t('roster.cancel')}
      </button>
    </form>
  );
}
