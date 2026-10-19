'use client';

import Link from 'next/link';
import { useEffect, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  maxImportFileBytes,
  useAddMembership,
  useImportPeople,
  useInvite,
  useRemoveMembership,
  useSetActive,
} from './api';
import { usePeople, useTracks, useUnits } from '@/lib/api/reference';
import type { PersonDetail, Unit } from '@/lib/api/types';
import { ApiError } from '@/lib/api/client';
import { xlsxType } from '@/lib/api/files';
import { AdminPage } from '@/components/ui/AdminPage';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { PersonData } from './PersonData';
import { Button } from '@/components/ui/Button';
import { cardClass, cardTitleClass } from '@/components/ui/Card';
import { Notice } from '@/components/ui/Notice';
import { tableClass, TableCard, tdClass, thClass } from '@/components/ui/TableCard';
import { UnitSelect } from '@/components/ui/UnitSelect';
import { controlClass, labelClass } from '@/components/ui/controls';
import { useFocusOnOpen } from '@/lib/useFocusOnOpen';

// PeopleScreen imports a staff list, where each row creates or updates one
// person with exactly one home unit, and manages the people: other units, a
// sign-in invite (a one-time code, shown once) and switching them off and
// on (AC-05), and their data under PDPA: a download, and an erasure once
// they are inactive (AC-61). An erased person is named as erased and is
// never switched back on. The API lists only the people the caller
// manages, a page at a time, and searches them by name or staff ID
// (AC-73): the screen shows the first page and adds the next on demand.
// While a new search loads, the last one's rows stay, marked busy, and
// nothing is said about the new search until it is answered.
export function PeopleScreen() {
  const { t } = useTranslation();
  const nameOf = (p: PersonDetail) => (p.erased ? t('people.erasedName') : p.name);
  const [search, setSearch] = useState('');
  const people = usePeople(search);
  const tracks = useTracks();
  const units = useUnits();
  const setActive = useSetActive();
  const [open, setOpen] = useState<string | null>(null);
  const list = people.data?.pages.flatMap((p) => p.people);
  const searching = people.isPlaceholderData;
  const opened = list?.find((p) => p.id === open);
  const unitName = new Map(units.data?.map((u) => [u.id, u.name]));
  const rankName = new Map(
    tracks.data?.flatMap((tr) => tr.ranks.map((r) => [r.id, `${tr.name} · ${r.name}`])),
  );
  return (
    <AdminPage title={t('people.title')}>
      {tracks.data?.length === 0 && (
        <Notice>
          {t('people.noTracks')}{' '}
          <Link href="/admin/tracks" className="font-medium text-primary underline">
            {t('people.addTrackFirst')}
          </Link>
        </Notice>
      )}
      {tracks.data && tracks.data.length > 0 && <ImportForm />}
      <SearchForm search={search} onSearch={setSearch} />
      {/* A new search over an empty last list has no busy rows to show it
          loads, so it says so. */}
      {(people.isPending || (searching && list?.length === 0)) && (
        <p className="text-muted-foreground">{t('app.loading')}</p>
      )}
      <ErrorMessage error={people.error ?? tracks.error ?? units.error ?? setActive.error} />
      {list?.length === 0 && !searching && (
        <p className="text-muted-foreground">
          {search === '' ? t('people.empty') : t('people.noMatch', { search })}
        </p>
      )}
      {list && list.length > 0 && (
        <TableCard label={t('people.title')}>
          {/* relative keeps the screen-reader-only header inside the
              scrolling region, so it never widens the page. */}
          <table className={`relative ${tableClass}`} aria-busy={searching}>
            <thead>
              <tr>
                <th className={thClass}>{t('people.staffId')}</th>
                <th className={thClass}>{t('people.name')}</th>
                <th className={thClass}>{t('people.rank')}</th>
                <th className={thClass}>{t('people.home')}</th>
                <th className={thClass}>{t('people.status')}</th>
                <th className={thClass}>
                  <span className="sr-only">{t('people.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {list.map((p) => (
                <tr key={p.id}>
                  <td className={`${tdClass} tabular-nums`}>{p.staffId}</td>
                  <td className={tdClass}>{nameOf(p)}</td>
                  <td className={tdClass}>{rankName.get(p.rankId)}</td>
                  <td className={tdClass}>{unitName.get(p.homeUnitId)}</td>
                  <td className={tdClass}>
                    {t(p.erased ? 'people.erased' : p.active ? 'people.active' : 'people.inactive')}
                  </td>
                  <td className={tdClass}>
                    {/* Each button shows its action and names its person to a
                        screen reader, which reads the buttons out of their row. */}
                    <div className="flex flex-wrap gap-2 whitespace-nowrap">
                      <Button
                        variant="outline"
                        size="tight"
                        aria-label={t('people.manage', { name: nameOf(p) })}
                        aria-expanded={open === p.id}
                        onClick={() => {
                          setOpen(open === p.id ? null : p.id);
                        }}
                      >
                        {t('people.manageShort')}
                      </Button>
                      {!p.erased && (
                        <Button
                          variant="outline"
                          size="tight"
                          aria-label={t(p.active ? 'people.deactivate' : 'people.reactivate', {
                            name: p.name,
                          })}
                          disabled={setActive.isPending}
                          onClick={() => {
                            setActive.mutate({ id: p.id, active: !p.active });
                          }}
                        >
                          {t(p.active ? 'people.deactivateShort' : 'people.reactivateShort')}
                        </Button>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </TableCard>
      )}
      {people.hasNextPage && !searching && (
        <Button
          variant="outline"
          className="self-start"
          disabled={people.isFetchingNextPage}
          onClick={() => {
            void people.fetchNextPage();
          }}
        >
          {t('people.more')}
        </Button>
      )}
      {opened && (
        <PersonPanel
          key={opened.id}
          person={opened}
          units={units.data ?? []}
          onClose={() => {
            setOpen(null);
          }}
        />
      )}
    </AdminPage>
  );
}

// maxDelay is the longest timeout a browser keeps: about 24.8 days.
const maxDelay = 2 ** 31 - 1;

// A Problem is one problem of a refused list, as far as it can be read.
type Problem = { line: number; column: string; code: string };

// problemsOf are the problems a refused import lists: the API sends the
// first of them, and how many there are in all.
function problemsOf(error: unknown): { shown: Problem[]; count: number } {
  if (!(error instanceof ApiError) || error.code !== 'import_invalid') {
    return { shown: [], count: 0 };
  }
  const listed: unknown = error.params.problems;
  const shown = Array.isArray(listed) ? listed.filter(isProblem) : [];
  const count = typeof error.params.count === 'number' ? error.params.count : shown.length;
  return { shown, count };
}

function isProblem(v: unknown): v is Problem {
  return (
    typeof v === 'object' &&
    v !== null &&
    'line' in v &&
    typeof v.line === 'number' &&
    'column' in v &&
    typeof v.column === 'string' &&
    'code' in v &&
    typeof v.code === 'string'
  );
}

// SearchForm asks the server for the people whose name or staff ID
// contains what is typed (AC-73), once it is sent; clearing the field and
// sending it lists everyone again.
function SearchForm(props: { search: string; onSearch: (search: string) => void }) {
  const { t } = useTranslation();
  const [text, setText] = useState(props.search);
  const id = useId();
  return (
    <form
      role="search"
      className="flex flex-wrap items-end gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        props.onSearch(text.trim());
      }}
    >
      <div className="flex flex-col gap-1">
        <label htmlFor={id} className={labelClass}>
          {t('people.search')}
        </label>
        <input
          id={id}
          type="search"
          value={text}
          className={controlClass}
          onChange={(e) => {
            setText(e.target.value);
          }}
        />
      </div>
      <Button type="submit" variant="outline">
        {t('people.searchSubmit')}
      </Button>
    </form>
  );
}

// ImportForm sends an .xlsx staff list. A list with any problem imports
// nothing, and every problem the API sends is listed by its line and
// column. The file input is not required, which jsdom cannot fill in: the
// button waits for a file instead.
function ImportForm() {
  const { t, i18n } = useTranslation();
  const importPeople = useImportPeople();
  const [file, setFile] = useState<File | null>(null);
  const fileId = useId();
  const tooLarge = file !== null && file.size > maxImportFileBytes;
  const error = importPeople.error;
  const { shown, count } = problemsOf(error);
  // text names a column or problem; one this app does not know yet is
  // named in general words, never by its raw code.
  const text = (prefix: string, key: string) =>
    t(i18n.exists(`${prefix}.${key}`) ? `${prefix}.${key}` : `${prefix}.other`);
  return (
    <form
      className={cardClass}
      onSubmit={(e) => {
        e.preventDefault();
        if (file && !tooLarge) {
          importPeople.mutate(file);
        }
      }}
    >
      <h2 className={cardTitleClass}>{t('people.import')}</h2>
      <p className="text-sm text-muted-foreground">{t('people.importHint')}</p>
      <div className="flex flex-col gap-1">
        <label htmlFor={fileId} className={labelClass}>
          {t('people.file')}
        </label>
        <input
          id={fileId}
          type="file"
          accept={`.xlsx,${xlsxType}`}
          className="max-w-full"
          onChange={(e) => {
            setFile(e.target.files?.[0] ?? null);
            // The last result or problems were about the last file.
            importPeople.reset();
          }}
        />
      </div>
      {tooLarge && (
        <p className="font-medium text-danger">
          {t('people.fileTooLarge', { mb: Math.floor(maxImportFileBytes / 1_000_000) })}
        </p>
      )}
      <ErrorMessage error={error} />
      {shown.length > 0 && (
        <ul className="list-disc pl-6 text-danger">
          {shown.map((p, i) => (
            <li key={`${String(i)}-${String(p.line)}-${p.column}-${p.code}`}>
              {t('people.problem', {
                line: p.line,
                column: text('people.column', p.column),
                text: text('people.problems', p.code),
              })}
            </li>
          ))}
        </ul>
      )}
      {count > shown.length && shown.length > 0 && (
        <p className="text-danger">{t('people.moreProblems', { count: count - shown.length })}</p>
      )}
      {importPeople.data && (
        <Notice tone="success" role="status">
          {t('people.imported', importPeople.data)}
        </Notice>
      )}
      <Button
        type="submit"
        disabled={!file || tooLarge || importPeople.isPending}
        className="self-start"
      >
        {t('people.importSubmit')}
      </Button>
    </form>
  );
}

// PersonPanel gives a person other units and a sign-in invite. The code is
// shown only while the panel is open, the person is active and the code has
// not expired; after that it is forgotten. The panel shows the error of its
// latest action only.
function PersonPanel(props: { person: PersonDetail; units: Unit[]; onClose: () => void }) {
  const { person, units } = props;
  const { t, i18n } = useTranslation();
  const add = useAddMembership();
  const remove = useRemoveMembership();
  const invite = useInvite();
  const [unitId, setUnitId] = useState('');
  const heading = useFocusOnOpen<HTMLHeadingElement>();
  const unitName = new Map(units.map((u) => [u.id, u.name]));
  const { reset: forgetCode } = invite;
  const expiresAt = invite.data ? Date.parse(invite.data.expiresAt) : Number.NaN;
  useEffect(() => {
    if (!person.active) {
      forgetCode();
    }
  }, [person.active, forgetCode]);
  useEffect(() => {
    if (Number.isNaN(expiresAt)) {
      return undefined;
    }
    const timer = setTimeout(forgetCode, Math.min(Math.max(expiresAt - Date.now(), 0), maxDelay));
    return () => {
      clearTimeout(timer);
    };
  }, [expiresAt, forgetCode]);
  // clearOthers forgets the errors of the panel's other actions, so only
  // the latest action's error is shown.
  const clearOthers = (keep: { isError: boolean; reset: () => void }) => {
    for (const action of [add, remove, invite]) {
      if (action !== keep && action.isError) {
        action.reset();
      }
    }
  };
  return (
    <section className={cardClass}>
      <h2 ref={heading} tabIndex={-1} className={cardTitleClass}>
        {person.erased ? t('people.erasedName') : person.name}
      </h2>
      <h3 className="font-medium">{t('people.secondary')}</h3>
      {person.secondaryUnitIds.length === 0 && (
        <p className="text-muted-foreground">{t('people.noSecondary')}</p>
      )}
      <ul className="flex flex-col divide-y divide-border">
        {person.secondaryUnitIds.map((id) => (
          <li key={id} className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 py-2">
            <span className="min-w-0">{unitName.get(id)}</span>
            <Button
              variant="outline"
              size="tight"
              disabled={remove.isPending}
              onClick={() => {
                clearOthers(remove);
                remove.mutate({ id: person.id, unitId: id });
              }}
            >
              {t('people.removeUnit', { unit: unitName.get(id) })}
            </Button>
          </li>
        ))}
      </ul>
      <UnitSelect
        label={t('people.addUnit')}
        units={units}
        value={unitId}
        none={t('people.pickUnit')}
        exclude={person.homeUnitId}
        onChange={setUnitId}
      />
      <Button
        variant="outline"
        disabled={!unitId || add.isPending}
        className="self-start"
        onClick={() => {
          clearOthers(add);
          add.mutate(
            { id: person.id, unitId },
            {
              onSuccess: () => {
                setUnitId('');
              },
            },
          );
        }}
      >
        {t('people.addUnitSubmit')}
      </Button>
      <ErrorMessage error={add.error ?? remove.error ?? invite.error} />
      {/* Empty when the person is erased, it takes no room and draws no line. */}
      <div className="flex flex-col gap-3 border-t border-border pt-3 empty:hidden">
        {person.active ? (
          <Button
            variant="secondary"
            disabled={invite.isPending}
            className="self-start"
            onClick={() => {
              clearOthers(invite);
              invite.mutate(person.id, {
                onSuccess: (given) => {
                  // A code that has expired already is never shown.
                  if (Date.parse(given.expiresAt) <= Date.now()) {
                    forgetCode();
                  }
                },
              });
            }}
          >
            {t('people.invite')}
          </Button>
        ) : (
          !person.erased && (
            <p className="text-muted-foreground">
              {t('people.inviteInactive', { name: person.name })}
            </p>
          )
        )}
        {person.active && invite.data && (
          <Notice tone="success" role="status">
            {Number.isNaN(expiresAt)
              ? t('people.codeNoExpiry', { code: invite.data.code })
              : t('people.code', {
                  code: invite.data.code,
                  until: new Date(expiresAt).toLocaleString(i18n.language),
                })}
          </Notice>
        )}
      </div>
      <PersonData person={person} />
      <Button variant="outline" className="self-start" onClick={props.onClose}>
        {t('people.close')}
      </Button>
    </section>
  );
}
