'use client';

import Link from 'next/link';
import { useEffect, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  permissions,
  roleKey,
  roleOf,
  useAddRole,
  useAssign,
  useAssignments,
  useRoles,
  useUnassign,
} from './api';
import { usePeople, useUnits } from '@/lib/api/reference';
import type { Permission, Role, RoleRef, Unit } from '@/lib/api/types';
import { ApiError } from '@/lib/api/client';
import { useLoadedSession } from '@/lib/api/queries';
import { useDebounced } from '@/lib/useDebounced';
import { AdminPage } from '@/components/ui/AdminPage';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Field } from '@/components/ui/Field';
import { UnitSelect } from '@/components/ui/UnitSelect';
import { Button } from '@/components/ui/Button';
import { Confirm } from '@/components/ui/Confirm';
import { cardClass, cardTitleClass } from '@/components/ui/Card';
import { checkClass, controlClass, labelClass } from '@/components/ui/controls';
import { Notice } from '@/components/ui/Notice';
import { TableCard, tableClass, tdClass, thClass } from '@/components/ui/TableCard';

// An Action is a change the screen makes, as far as showing only the latest
// one's refusal needs it.
type Action = { isError: boolean; isSuccess: boolean; reset: () => void };

// RolesScreen gives people roles at units, where a role's permissions apply
// to the unit and its whole subtree, and creates custom roles from any set
// of permissions (AC-06). The API decides what the admin may grant and
// refuses the rest; the screen shows its reason, or what it did, for the
// latest action only. Removing one's own role is asked about first. The
// assignments come a page at a time (AC-73): the screen shows the first
// and adds the next on demand.
export function RolesScreen() {
  const { t } = useTranslation();
  const roles = useRoles();
  const assignments = useAssignments();
  const listed = assignments.data?.pages.flatMap((p) => p.assignments);
  const units = useUnits();
  const unassign = useUnassign();
  const assign = useAssign();
  const add = useAddRole();
  const me = useLoadedSession().data?.person.id;
  const [confirming, setConfirming] = useState<string | null>(null);
  const unitName = new Map(units.data?.map((u) => [u.id, u.name]));
  const roleName = (r: RoleRef) => {
    if (r.builtin) {
      return t(`roles.builtin.${r.builtin}`);
    }
    return roles.data?.find((x) => x.role.customId === r.customId)?.name ?? t('roles.unknownRole');
  };
  // latest forgets the outcome of the screen's other actions, so only the
  // latest action's refusal or result shows.
  const latest = (keep: Action) => {
    const actions: Action[] = [unassign, assign, add];
    for (const action of actions) {
      if (action !== keep && (action.isError || action.isSuccess)) {
        action.reset();
      }
    }
  };
  const remove = (id: string) => {
    latest(unassign);
    unassign.mutate(id);
  };
  let done = '';
  if (unassign.isSuccess) {
    done = t('roles.removed');
  } else if (assign.isSuccess) {
    done = t('roles.given');
  } else if (add.data) {
    done = t('roles.created', { name: add.data.name ?? '' });
  }
  return (
    <AdminPage title={t('roles.title')}>
      {assignments.isPending && <p className="text-muted-foreground">{t('app.loading')}</p>}
      <ErrorMessage error={assignments.error ?? roles.error ?? units.error ?? unassign.error} />
      {/* Empty, it takes no room; it stays in the page so what it says is read. */}
      <p
        role="status"
        className="rounded-control bg-success-soft px-4 py-3 text-success empty:sr-only"
      >
        {done}
      </p>
      {listed?.length === 0 && <p className="text-muted-foreground">{t('roles.empty')}</p>}
      {listed && listed.length > 0 && (
        <TableCard label={t('roles.title')}>
          <table className={tableClass}>
            <thead>
              <tr>
                <th scope="col" className={thClass}>
                  {t('roles.person')}
                </th>
                <th scope="col" className={thClass}>
                  {t('roles.role')}
                </th>
                <th scope="col" className={thClass}>
                  {t('roles.unit')}
                </th>
                <th scope="col" className={thClass}>
                  <span className="sr-only">{t('roles.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {listed.map((a) => (
                <tr key={a.id}>
                  <td className={tdClass}>
                    {a.staffId} {a.personName}
                  </td>
                  <td className={tdClass}>{roleName(a.role)}</td>
                  <td className={tdClass}>{unitName.get(a.unitId)}</td>
                  <td className={tdClass}>
                    {confirming === a.id ? (
                      <Confirm
                        question={t('roles.confirmSelf')}
                        yes={t('roles.yes')}
                        no={t('roles.no')}
                        size="tight"
                        onAnswer={(yes) => {
                          setConfirming(null);
                          if (yes) {
                            remove(a.id);
                          }
                        }}
                      />
                    ) : (
                      <Button
                        variant="outline"
                        size="tight"
                        disabled={unassign.isPending}
                        onClick={() => {
                          if (a.personId === me) {
                            setConfirming(a.id);
                          } else {
                            remove(a.id);
                          }
                        }}
                      >
                        {t('roles.remove', { role: roleName(a.role), name: a.personName })}
                      </Button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </TableCard>
      )}
      {assignments.hasNextPage && (
        <Button
          variant="outline"
          className="self-start"
          disabled={assignments.isFetchingNextPage}
          onClick={() => {
            void assignments.fetchNextPage();
          }}
        >
          {t('roles.more')}
        </Button>
      )}
      {roles.data && units.data && (
        <AssignForm
          roles={roles.data}
          roleName={roleName}
          units={units.data}
          assign={assign}
          onAct={() => {
            latest(assign);
          }}
        />
      )}
      <RoleForm
        add={add}
        onAct={() => {
          latest(add);
        }}
      />
    </AdminPage>
  );
}

// assignErrorOf is the refusal of an assignment as the form shows it: a
// person_inactive there is about the person chosen, not the admin.
function assignErrorOf(error: unknown): unknown {
  if (error instanceof ApiError && error.code === 'person_inactive') {
    return new ApiError(error.status, 'assignee_inactive');
  }
  return error;
}

// findDelayMs is how long AssignForm waits after the last key typed in
// its search before asking the server.
const findDelayMs = 300;

// AssignForm gives an active person a role at a unit. It finds the person
// on the server, by name or staff ID as it is typed (AC-73), offering the
// active people of the pages read, and reads on past pages with no active
// person while more follow. The find box stays outside the form, so Enter
// in it gives no role, and stays while a search loads or fails. A chosen
// person the search no longer lists is forgotten. It needs the people
// list, which needs people.manage: without it, or with no one to choose,
// it says so instead.
function AssignForm(props: {
  roles: Role[];
  roleName: (r: RoleRef) => string;
  units: Unit[];
  assign: ReturnType<typeof useAssign>;
  onAct: () => void;
}) {
  const { assign } = props;
  const { t } = useTranslation();
  const [find, setFind] = useState('');
  const search = useDebounced(find.trim(), findDelayMs);
  const people = usePeople(search);
  const [personId, setPersonId] = useState('');
  const [unitId, setUnitId] = useState(props.units[0]?.id ?? '');
  const [role, setRole] = useState(props.roles[0] ? roleKey(props.roles[0].role) : '');
  const ids = { find: useId(), person: useId(), role: useId() };
  // searching: the last search's people stand in while a new one loads.
  const searching = people.isPlaceholderData;
  const active = people.data?.pages.flatMap((p) => p.people).filter((p) => p.active);
  // readOn: the pages read hold no active person, and another follows.
  const readOn = !searching && !people.isError && active?.length === 0 && people.hasNextPage;
  // next is the cursor of the page to read on to, if any. The effect keys
  // on it rather than on isFetchingNextPage, whose true may never reach a
  // render when a page comes back at once: each page read moves the cursor
  // on, so the effect runs again after every page. While the query is
  // fetching it waits, and runs again once it stops.
  const next = readOn ? people.data?.pages.at(-1)?.next : undefined;
  const { isFetching, fetchNextPage } = people;
  useEffect(() => {
    if (next !== undefined && !isFetching) {
      void fetchNextPage();
    }
  }, [next, isFetching, fetchNextPage]);
  // answered: active is all the search finds, as far as it is read. A
  // failed page is no answer: what follows it is unknown.
  const answered = active !== undefined && !searching && !readOn && !people.isError;
  // Nobody to choose at all, as against nobody the search finds.
  const nobody = search === '' && answered && active.length === 0;
  // A chosen person an answered search no longer lists is no choice, and
  // is forgotten, so widening the search does not choose them again. While
  // a search loads, reads on or fails, the choice waits.
  const listed = active?.some((p) => p.id === personId) ?? false;
  if (personId !== '' && !listed && answered) {
    setPersonId('');
  }
  const person = listed ? personId : '';
  // choose keeps a new choice and forgets the outcome of the last one.
  const choose = (set: (value: string) => void) => (value: string) => {
    set(value);
    if (assign.isError || assign.isSuccess) {
      assign.reset();
    }
  };
  const forbidden = people.error instanceof ApiError && people.error.code === 'forbidden';
  return (
    <section className={cardClass}>
      <h2 className={cardTitleClass}>{t('roles.assign')}</h2>
      {!forbidden && !nobody && (
        <div className="flex flex-col gap-1">
          <label htmlFor={ids.find} className={labelClass}>
            {t('roles.findPerson')}
          </label>
          <input
            id={ids.find}
            type="search"
            value={find}
            className={controlClass}
            onChange={(e) => {
              setFind(e.target.value);
            }}
          />
          {answered && active.length === 0 && (
            <p className="text-sm text-muted-foreground">{t('roles.noMatch', { search })}</p>
          )}
        </div>
      )}
      {(people.isPending || readOn) && <p className="text-muted-foreground">{t('app.loading')}</p>}
      {forbidden ? (
        <Notice>{t('roles.cannotListPeople')}</Notice>
      ) : (
        <ErrorMessage error={people.error} />
      )}
      {nobody && (
        <Notice>
          {t('roles.noPeople')}{' '}
          <Link href="/admin/people" className="font-medium text-primary underline">
            {t('roles.importFirst')}
          </Link>
        </Notice>
      )}
      {active && !nobody && (
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            props.onAct();
            assign.mutate(
              { personId: person, unitId, role: roleOf(role) },
              {
                onSuccess: () => {
                  setPersonId('');
                },
              },
            );
          }}
        >
          <div className="flex flex-col gap-1">
            <label htmlFor={ids.person} className={labelClass}>
              {t('roles.person')}
            </label>
            <select
              id={ids.person}
              required
              value={person}
              className={controlClass}
              onChange={(e) => {
                choose(setPersonId)(e.target.value);
              }}
            >
              <option value="">{t('roles.pickPerson')}</option>
              {active.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.staffId} {p.name}
                </option>
              ))}
            </select>
          </div>
          <div className="flex flex-col gap-1">
            <label htmlFor={ids.role} className={labelClass}>
              {t('roles.role')}
            </label>
            <select
              id={ids.role}
              value={role}
              className={controlClass}
              onChange={(e) => {
                choose(setRole)(e.target.value);
              }}
            >
              {props.roles.map((r) => (
                <option key={roleKey(r.role)} value={roleKey(r.role)}>
                  {props.roleName(r.role)}
                </option>
              ))}
            </select>
          </div>
          <UnitSelect
            label={t('roles.unit')}
            units={props.units}
            value={unitId}
            onChange={choose(setUnitId)}
          />
          <p className="text-sm text-muted-foreground">{t('roles.subtree')}</p>
          <ErrorMessage error={assignErrorOf(assign.error)} />
          <Button
            type="submit"
            disabled={!person || !role || !unitId || assign.isPending}
            className="self-start"
          >
            {t('roles.assignSubmit')}
          </Button>
        </form>
      )}
    </section>
  );
}

// RoleForm creates a custom role from a name and any set of the catalogue's
// permissions. The API refuses a permission the admin does not hold at the
// root.
function RoleForm(props: { add: ReturnType<typeof useAddRole>; onAct: () => void }) {
  const { add } = props;
  const { t } = useTranslation();
  const [name, setName] = useState('');
  const [chosen, setChosen] = useState<Permission[]>([]);
  // forget forgets the outcome of the last role sent, once it changes.
  const forget = () => {
    if (add.isError || add.isSuccess) {
      add.reset();
    }
  };
  return (
    <form
      className={cardClass}
      onSubmit={(e) => {
        e.preventDefault();
        props.onAct();
        add.mutate(
          { name, permissions: chosen },
          {
            onSuccess: () => {
              setName('');
              setChosen([]);
            },
          },
        );
      }}
    >
      <h2 className={cardTitleClass}>{t('roles.custom')}</h2>
      <Field
        label={t('roles.name')}
        value={name}
        onChange={(v) => {
          setName(v);
          forget();
        }}
        autoComplete="off"
      />
      <fieldset className="flex flex-col gap-1">
        <legend className={labelClass}>{t('roles.permissions')}</legend>
        <div className="grid gap-x-4 sm:grid-cols-2">
          {permissions.map((p) => (
            <label key={p} className="flex min-h-11 items-center gap-3">
              <input
                type="checkbox"
                checked={chosen.includes(p)}
                className={checkClass}
                onChange={(e) => {
                  const on = e.target.checked;
                  setChosen((c) => (on ? [...c, p] : c.filter((x) => x !== p)));
                  forget();
                }}
              />
              {t(`roles.permission.${p}`)}
            </label>
          ))}
        </div>
      </fieldset>
      <ErrorMessage error={add.error} />
      <Button type="submit" disabled={add.isPending} className="self-start">
        {t('roles.customSubmit')}
      </Button>
    </form>
  );
}
