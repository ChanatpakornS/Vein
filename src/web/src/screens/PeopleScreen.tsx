'use client';

import Link from 'next/link';
import { useEffect, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  maxImportFileBytes,
  useAddMembership,
  useImportPeople,
  useInvite,
  usePeople,
  useRemoveMembership,
  useSetActive,
  useTracks,
  useUnits,
  type PersonDetail,
  type Unit,
} from '../api/admin';
import { ApiError } from '../api/client';
import { AdminPage } from '../components/AdminPage';
import { ErrorMessage } from '../components/ErrorMessage';
import { PersonData } from '../components/PersonData';
import { UnitSelect } from '../components/UnitSelect';
import { useFocusOnOpen } from '../components/useFocusOnOpen';

// PeopleScreen imports a staff list, where each row creates or updates one
// person with exactly one home unit, and manages the people: other units, a
// sign-in invite (a one-time code, shown once) and switching them off and
// on (AC-05), and their data under PDPA: a download, and an erasure once
// they are inactive (AC-61). An erased person is named as erased and is
// never switched back on. The API lists only the people the caller
// manages.
export function PeopleScreen() {
  const { t } = useTranslation();
  const nameOf = (p: PersonDetail) => (p.erased ? t('people.erasedName') : p.name);
  const people = usePeople();
  const tracks = useTracks();
  const units = useUnits();
  const setActive = useSetActive();
  const [open, setOpen] = useState<string | null>(null);
  const opened = people.data?.find((p) => p.id === open);
  const unitName = new Map(units.data?.map((u) => [u.id, u.name]));
  const rankName = new Map(
    tracks.data?.flatMap((tr) => tr.ranks.map((r) => [r.id, `${tr.name} · ${r.name}`])),
  );
  return (
    <AdminPage title={t('people.title')}>
      {tracks.data?.length === 0 && (
        <p>
          {t('people.noTracks')}{' '}
          <Link href="/admin/tracks" className="underline">
            {t('people.addTrackFirst')}
          </Link>
        </p>
      )}
      {tracks.data && tracks.data.length > 0 && <ImportForm />}
      {people.isPending && <p>{t('app.loading')}</p>}
      <ErrorMessage error={people.error ?? tracks.error ?? units.error ?? setActive.error} />
      {people.data?.length === 0 && <p>{t('people.empty')}</p>}
      {people.data && people.data.length > 0 && (
        <div className="relative overflow-x-auto">
          <table className="w-full text-left">
            <thead>
              <tr>
                <th>{t('people.staffId')}</th>
                <th>{t('people.name')}</th>
                <th>{t('people.rank')}</th>
                <th>{t('people.home')}</th>
                <th>{t('people.status')}</th>
                <th>
                  <span className="sr-only">{t('people.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {people.data.map((p) => (
                <tr key={p.id}>
                  <td>{p.staffId}</td>
                  <td>{nameOf(p)}</td>
                  <td>{rankName.get(p.rankId)}</td>
                  <td>{unitName.get(p.homeUnitId)}</td>
                  <td>
                    {t(p.erased ? 'people.erased' : p.active ? 'people.active' : 'people.inactive')}
                  </td>
                  <td>
                    <div className="flex flex-wrap gap-2">
                      <button
                        type="button"
                        aria-expanded={open === p.id}
                        className="rounded border border-input px-3 py-1"
                        onClick={() => {
                          setOpen(open === p.id ? null : p.id);
                        }}
                      >
                        {t('people.manage', { name: nameOf(p) })}
                      </button>
                      {!p.erased && (
                        <button
                          type="button"
                          disabled={setActive.isPending}
                          className="rounded border border-input px-3 py-1"
                          onClick={() => {
                            setActive.mutate({ id: p.id, active: !p.active });
                          }}
                        >
                          {t(p.active ? 'people.deactivate' : 'people.reactivate', {
                            name: p.name,
                          })}
                        </button>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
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
      className="flex flex-col gap-3 rounded border border-border p-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (file && !tooLarge) {
          importPeople.mutate(file);
        }
      }}
    >
      <h2 className="font-semibold">{t('people.import')}</h2>
      <p className="text-sm text-muted-foreground">{t('people.importHint')}</p>
      <label htmlFor={fileId} className="font-medium">
        {t('people.file')}
      </label>
      <input
        id={fileId}
        type="file"
        accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
        onChange={(e) => {
          setFile(e.target.files?.[0] ?? null);
          // The last result or problems were about the last file.
          importPeople.reset();
        }}
      />
      {tooLarge && (
        <p className="text-danger">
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
        <p role="status" className="text-success">
          {t('people.imported', importPeople.data)}
        </p>
      )}
      <button
        type="submit"
        disabled={!file || tooLarge || importPeople.isPending}
        className="self-start rounded bg-primary px-4 py-2 text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
      >
        {t('people.importSubmit')}
      </button>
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
    <section className="flex flex-col gap-3 rounded border border-border p-3">
      <h2 ref={heading} tabIndex={-1} className="font-semibold">
        {person.erased ? t('people.erasedName') : person.name}
      </h2>
      <h3 className="font-medium">{t('people.secondary')}</h3>
      {person.secondaryUnitIds.length === 0 && <p>{t('people.noSecondary')}</p>}
      <ul className="flex flex-col gap-1">
        {person.secondaryUnitIds.map((id) => (
          <li key={id} className="flex items-center justify-between gap-2">
            {unitName.get(id)}
            <button
              type="button"
              disabled={remove.isPending}
              className="rounded border border-input px-3 py-1"
              onClick={() => {
                clearOthers(remove);
                remove.mutate({ id: person.id, unitId: id });
              }}
            >
              {t('people.removeUnit', { unit: unitName.get(id) })}
            </button>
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
      <button
        type="button"
        disabled={!unitId || add.isPending}
        className="self-start rounded border border-input px-3 py-1"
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
      </button>
      <ErrorMessage error={add.error ?? remove.error ?? invite.error} />
      {person.active ? (
        <button
          type="button"
          disabled={invite.isPending}
          className="self-start rounded bg-primary px-4 py-2 text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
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
        </button>
      ) : (
        !person.erased && <p>{t('people.inviteInactive', { name: person.name })}</p>
      )}
      {person.active && invite.data && (
        <p role="status">
          {Number.isNaN(expiresAt)
            ? t('people.codeNoExpiry', { code: invite.data.code })
            : t('people.code', {
                code: invite.data.code,
                until: new Date(expiresAt).toLocaleString(i18n.language),
              })}
        </p>
      )}
      <PersonData person={person} />
      <button
        type="button"
        className="self-start rounded border border-input px-3 py-1"
        onClick={props.onClose}
      >
        {t('people.close')}
      </button>
    </section>
  );
}
