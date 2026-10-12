'use client';

import Link from 'next/link';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  permissions,
  roleKey,
  roleOf,
  useAddRole,
  useAssign,
  useAssignments,
  usePeople,
  useRoles,
  useUnassign,
  useUnits,
  type Permission,
  type Role,
  type RoleRef,
  type Unit,
} from '../api/admin';
import { ApiError } from '../api/client';
import { useLoadedSession } from '../api/queries';
import { AdminPage } from '../components/AdminPage';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';
import { UnitSelect } from '../components/UnitSelect';
import { useFocusOnOpen } from '../components/useFocusOnOpen';

// An Action is a change the screen makes, as far as showing only the latest
// one's refusal needs it.
type Action = { isError: boolean; isSuccess: boolean; reset: () => void };

// RolesScreen gives people roles at units, where a role's permissions apply
// to the unit and its whole subtree, and creates custom roles from any set
// of permissions (AC-06). The API decides what the admin may grant and
// refuses the rest; the screen shows its reason, or what it did, for the
// latest action only. Removing one's own role is asked about first.
export function RolesScreen() {
  const { t } = useTranslation();
  const roles = useRoles();
  const assignments = useAssignments();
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
      {assignments.isPending && <p>{t('app.loading')}</p>}
      <ErrorMessage error={assignments.error ?? roles.error ?? units.error ?? unassign.error} />
      <p role="status" className="text-success">
        {done}
      </p>
      {assignments.data?.length === 0 && <p>{t('roles.empty')}</p>}
      {assignments.data && assignments.data.length > 0 && (
        <div className="overflow-x-auto">
          <table className="w-full text-left">
            <thead>
              <tr>
                <th>{t('roles.person')}</th>
                <th>{t('roles.role')}</th>
                <th>{t('roles.unit')}</th>
                <th>
                  <span className="sr-only">{t('roles.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {assignments.data.map((a) => (
                <tr key={a.id}>
                  <td>
                    {a.staffId} {a.personName}
                  </td>
                  <td>{roleName(a.role)}</td>
                  <td>{unitName.get(a.unitId)}</td>
                  <td>
                    {confirming === a.id ? (
                      <SelfConfirm
                        onAnswer={(yes) => {
                          setConfirming(null);
                          if (yes) {
                            remove(a.id);
                          }
                        }}
                      />
                    ) : (
                      <button
                        type="button"
                        disabled={unassign.isPending}
                        className="rounded border border-input px-3 py-1"
                        onClick={() => {
                          if (a.personId === me) {
                            setConfirming(a.id);
                          } else {
                            remove(a.id);
                          }
                        }}
                      >
                        {t('roles.remove', { role: roleName(a.role), name: a.personName })}
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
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

// SelfConfirm asks whether the signed-in person means to remove their own
// role, which may take away their access to this page. It takes focus when
// it appears.
function SelfConfirm(props: { onAnswer: (yes: boolean) => void }) {
  const { t } = useTranslation();
  const question = useFocusOnOpen<HTMLParagraphElement>();
  return (
    <div className="flex flex-col gap-2">
      <p ref={question} tabIndex={-1}>
        {t('roles.confirmSelf')}
      </p>
      <div className="flex gap-2">
        <button
          type="button"
          className="rounded border border-input px-3 py-1"
          onClick={() => {
            props.onAnswer(true);
          }}
        >
          {t('roles.yes')}
        </button>
        <button
          type="button"
          className="rounded border border-input px-3 py-1"
          onClick={() => {
            props.onAnswer(false);
          }}
        >
          {t('roles.no')}
        </button>
      </div>
    </div>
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

// AssignForm gives an active person a role at a unit. It needs the people
// list, which needs people.manage: without it, or with no one to choose, it
// says so instead.
function AssignForm(props: {
  roles: Role[];
  roleName: (r: RoleRef) => string;
  units: Unit[];
  assign: ReturnType<typeof useAssign>;
  onAct: () => void;
}) {
  const { assign } = props;
  const { t } = useTranslation();
  const people = usePeople();
  const [personId, setPersonId] = useState('');
  const [unitId, setUnitId] = useState(props.units[0]?.id ?? '');
  const [role, setRole] = useState(props.roles[0] ? roleKey(props.roles[0].role) : '');
  const ids = { person: useId(), role: useId() };
  const active = people.data?.filter((p) => p.active);
  // A chosen person who has left the list is no choice.
  const person = active?.some((p) => p.id === personId) ? personId : '';
  // choose keeps a new choice and forgets the outcome of the last one.
  const choose = (set: (value: string) => void) => (value: string) => {
    set(value);
    if (assign.isError || assign.isSuccess) {
      assign.reset();
    }
  };
  const forbidden = people.error instanceof ApiError && people.error.code === 'forbidden';
  return (
    <section className="flex flex-col gap-3 rounded border border-border p-3">
      <h2 className="font-semibold">{t('roles.assign')}</h2>
      {people.isPending && <p>{t('app.loading')}</p>}
      {forbidden ? <p>{t('roles.cannotListPeople')}</p> : <ErrorMessage error={people.error} />}
      {active?.length === 0 && (
        <p>
          {t('roles.noPeople')}{' '}
          <Link href="/admin/people" className="underline">
            {t('roles.importFirst')}
          </Link>
        </p>
      )}
      {active && active.length > 0 && (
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
          <label htmlFor={ids.person} className="font-medium">
            {t('roles.person')}
          </label>
          <select
            id={ids.person}
            required
            value={person}
            className="rounded border border-input px-3 py-2"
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
          <label htmlFor={ids.role} className="font-medium">
            {t('roles.role')}
          </label>
          <select
            id={ids.role}
            value={role}
            className="rounded border border-input px-3 py-2"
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
          <UnitSelect
            label={t('roles.unit')}
            units={props.units}
            value={unitId}
            onChange={choose(setUnitId)}
          />
          <p className="text-sm text-muted-foreground">{t('roles.subtree')}</p>
          <ErrorMessage error={assignErrorOf(assign.error)} />
          <button
            type="submit"
            disabled={!person || !role || !unitId || assign.isPending}
            className="self-start rounded bg-primary px-4 py-2 text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
          >
            {t('roles.assignSubmit')}
          </button>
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
      className="flex flex-col gap-3 rounded border border-border p-3"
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
      <h2 className="font-semibold">{t('roles.custom')}</h2>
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
        <legend className="font-medium">{t('roles.permissions')}</legend>
        {permissions.map((p) => (
          <label key={p} className="flex items-center gap-2">
            <input
              type="checkbox"
              checked={chosen.includes(p)}
              onChange={(e) => {
                const on = e.target.checked;
                setChosen((c) => (on ? [...c, p] : c.filter((x) => x !== p)));
                forget();
              }}
            />
            {t(`roles.permission.${p}`)}
          </label>
        ))}
      </fieldset>
      <ErrorMessage error={add.error} />
      <button
        type="submit"
        disabled={add.isPending}
        className="self-start rounded bg-primary px-4 py-2 text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
      >
        {t('roles.customSubmit')}
      </button>
    </form>
  );
}
