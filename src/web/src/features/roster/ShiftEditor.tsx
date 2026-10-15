'use client';

import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useTracks } from '@/lib/api/reference';
import type { ShiftType, Track } from '@/lib/api/types';
import { useRemoveShift, useSaveShift } from './api';
import type { Roster, RosterPerson, Shift } from '@/lib/api/types';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Button, buttonClass } from '@/components/ui/Button';
import { cardClass, cardTitleClass } from '@/components/ui/Card';
import { controlClass, labelClass } from '@/components/ui/controls';
import { Notice } from '@/components/ui/Notice';
import { useFocusOnOpen } from '@/lib/useFocusOnOpen';
import { dateAt, dateOf, daysIn, formatDate, formatTime } from '@/lib/i18n/format';

// ShiftEditor is a Roster Manager's view of one person's day on a roster
// (AC-14): the shifts they hold that day with their times and minimum rank
// (AC-15), each of which can be changed or removed, and a way to add one.
// typesHere are the shift types that apply at the roster's unit; a person
// with none of their track is told so, as is one who is not a member of the
// unit, rather than offered a form the API would refuse. It loads the
// tracks, for their ranks, only once a day is picked. The form follows its
// shift by id, so it closes when the shift goes; while a save or a removal
// is under way neither another save nor a removal starts. Focus moves to a
// form when it opens, and back to Add, or the heading when there is none,
// when it closes or a shift is removed.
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
  const add = useRef<HTMLButtonElement>(null);
  const remove = useRemoveShift();
  const save = useSaveShift();
  // busy is set from the press of Save or Remove until its outcome, so a
  // second press before the render that disables the button sends nothing.
  const busy = useRef(false);
  const working = save.isPending || remove.isPending;
  // opened is the id of the shift being changed, 'new' while one is added,
  // or null; form is that shift, as long as the roster still holds it.
  const [opened, setOpened] = useState<string | null>(null);
  const form = opened === 'new' ? 'new' : (roster.shifts.find((s) => s.id === opened) ?? null);
  // back counts the times focus is to go back to the day; the effect after
  // each one's render moves it.
  const [back, setBack] = useState(0);
  useEffect(() => {
    if (back > 0) {
      (add.current ?? heading.current)?.focus();
    }
  }, [back, heading]);
  const open = (next: string) => {
    // An earlier refusal is about a shift this form is not.
    remove.reset();
    save.reset();
    setOpened(next);
  };
  const close = () => {
    setOpened(null);
    setBack((n) => n + 1);
  };
  const typeOf = new Map(types.map((st) => [st.id, st]));
  const rankOf = new Map(tracks.data?.flatMap((tr) => tr.ranks.map((r) => [r.id, r.name])));
  const held = roster.shifts.filter((s) => s.holderId === person.id && s.date === date);
  const own = typesHere.filter((st) => st.trackId === person.trackId);
  const zone = roster.timeZone;
  return (
    <section aria-labelledby={headingId} className={cardClass}>
      <h2 id={headingId} ref={heading} tabIndex={-1} className={cardTitleClass}>
        {t('roster.editorTitle', { name: person.name, date: formatDate(date, lng) })}
      </h2>
      <ErrorMessage error={tracks.error} />
      {tracks.isPending && <p className="text-muted-foreground">{t('app.loading')}</p>}
      {tracks.data && (
        <>
          {held.length === 0 ? (
            <p className="text-muted-foreground">{t('roster.noShifts')}</p>
          ) : (
            <ul className="flex flex-col divide-y divide-border">
              {held.map((s) => {
                const code = typeOf.get(s.shiftTypeId)?.code ?? '?';
                const end = formatTime(s.endsAt, zone, lng);
                return (
                  <li
                    key={s.id}
                    className="flex flex-wrap items-center gap-x-3 gap-y-2 py-3 first:pt-0 last:pb-0"
                  >
                    <span className="min-w-0 grow tabular-nums">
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
                    <Button
                      variant="outline"
                      size="tight"
                      disabled={working}
                      onClick={() => {
                        open(s.id);
                      }}
                    >
                      {t('roster.change', { code })}
                    </Button>
                    <Button
                      variant="outline"
                      size="tight"
                      disabled={working}
                      onClick={() => {
                        if (busy.current) {
                          return;
                        }
                        busy.current = true;
                        save.reset();
                        remove.mutate(s.id, {
                          onSuccess: () => {
                            setOpened((o) => (o === s.id ? null : o));
                            setBack((n) => n + 1);
                          },
                          onSettled: () => {
                            busy.current = false;
                          },
                        });
                      }}
                    >
                      {t('roster.remove', { code })}
                    </Button>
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
              // A plain button, as Button takes no ref: focus comes back to it.
              <button
                ref={add}
                type="button"
                className={buttonClass('outline', 'self-start', 'tight')}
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
              save={save}
              working={working}
              onSave={(change) => {
                if (busy.current) {
                  return;
                }
                busy.current = true;
                save.mutate(change, {
                  onSuccess: close,
                  onSettled: () => {
                    busy.current = false;
                  },
                });
              }}
              onDone={close}
            />
          )}
        </>
      )}
      <Button variant="ghost" className="self-start" onClick={onClose}>
        {t('roster.close')}
      </Button>
    </section>
  );
}

type SaveShift = ReturnType<typeof useSaveShift>;

// ShiftForm adds a shift for person on date, or changes shift: its day,
// its holder, its type and its minimum rank, the holder's own when left as
// it is (AC-15). A minimum rank that is not of the holder's track is not
// kept, and the form says so. A holder who is not a member of the unit, or
// has no type of their track here, is told why instead of offered Save.
// save is the editor's, sent through onSave, and working holds Save while
// it or a removal is under way.
function ShiftForm({
  roster,
  person,
  date,
  shift,
  typesHere,
  tracks,
  save,
  working,
  onSave,
  onDone,
}: {
  roster: Roster;
  person: RosterPerson;
  date: string;
  shift: Shift | null;
  typesHere: ShiftType[];
  tracks: Track[];
  save: SaveShift;
  working: boolean;
  onSave: (change: Parameters<SaveShift['mutate']>[0]) => void;
  onDone: () => void;
}) {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const title = useFocusOnOpen<HTMLHeadingElement>();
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
  // lost is the name of a minimum rank that is set but not of the
  // holder's track, so not what Save sends.
  const lost =
    minRankId !== '' && chosenRank === ''
      ? (tracks.flatMap((tr) => tr.ranks).find((r) => r.id === minRankId)?.name ?? '?')
      : '';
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
      className="flex flex-col gap-3 border-t border-border pt-4"
      onSubmit={(e) => {
        e.preventDefault();
        onSave({
          ...(shift ? { id: shift.id } : {}),
          unitId: roster.unitId,
          month: roster.month,
          body: {
            date: day,
            shiftTypeId: chosenType,
            holderId,
            ...(chosenRank ? { minRankId: chosenRank } : {}),
          },
        });
      }}
    >
      <h3 ref={title} tabIndex={-1} className="font-semibold">
        {t(shift ? 'roster.changeTitle' : 'roster.addTitle')}
      </h3>
      <div className="flex flex-col gap-1">
        <label htmlFor={ids.day} className={labelClass}>
          {t('roster.day')}
        </label>
        <select
          id={ids.day}
          value={day}
          className={controlClass}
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
      </div>
      <div className="flex flex-col gap-1">
        <label htmlFor={ids.holder} className={labelClass}>
          {t('roster.holder')}
        </label>
        <select
          id={ids.holder}
          value={holderId}
          className={controlClass}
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
      </div>
      {!holder.member ? (
        <p>{t('roster.notMember', { name: holder.name })}</p>
      ) : own.length === 0 ? (
        <p>{t('roster.noTypes')}</p>
      ) : (
        <>
          <div className="flex flex-col gap-1">
            <label htmlFor={ids.type} className={labelClass}>
              {t('roster.type')}
            </label>
            <select
              id={ids.type}
              value={chosenType}
              className={controlClass}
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
          </div>
          {lost && <Notice tone="warning">{t('roster.rankLost', { rank: lost })}</Notice>}
          <div className="flex flex-col gap-1">
            <label htmlFor={ids.rank} className={labelClass}>
              {t('roster.minRank')}
            </label>
            <select
              id={ids.rank}
              value={chosenRank}
              className={controlClass}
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
          </div>
          <ErrorMessage error={save.error} />
        </>
      )}
      <div className="flex flex-wrap gap-2">
        {holder.member && own.length > 0 && (
          <Button type="submit" disabled={working}>
            {t('roster.save')}
          </Button>
        )}
        <Button variant="ghost" onClick={onDone}>
          {t('roster.cancel')}
        </Button>
      </div>
    </form>
  );
}
