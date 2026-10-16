'use client';

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useAddUnit, useChangeUnit } from './api';
import { useUnits, withDepth } from '@/lib/api/reference';
import type { Unit } from '@/lib/api/types';
import { AdminPage } from '@/components/ui/AdminPage';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Field } from '@/components/ui/Field';
import { UnitSelect } from '@/components/ui/UnitSelect';
import { Button } from '@/components/ui/Button';
import { Card, cardClass, cardTitleClass } from '@/components/ui/Card';
import { checkClass } from '@/components/ui/controls';
import { useFocusOnOpen } from '@/lib/useFocusOnOpen';

// UnitsScreen edits the unit tree (AC-01): it lists the units under the
// organisation, the root, adds a unit under any unit, and renames, moves or
// marks a unit as a trading boundary (AC-02). The root is always a
// boundary and has no parent.
export function UnitsScreen() {
  const { t } = useTranslation();
  const units = useUnits();
  const [editing, setEditing] = useState<Unit | null>(null);
  const list = units.data ?? [];
  return (
    <AdminPage title={t('units.title')}>
      {units.isPending && <p className="text-muted-foreground">{t('app.loading')}</p>}
      <ErrorMessage error={units.error} />
      {list.length > 0 && (
        <Card flush>
          <ul className="flex flex-col divide-y divide-border">
            {withDepth(list).map((u) => (
              <li
                key={u.id}
                className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 px-4 py-2"
              >
                <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
                  <span>
                    <span aria-hidden="true" className="text-muted-foreground">
                      {'— '.repeat(u.depth)}
                    </span>
                    {u.name}
                  </span>
                  {u.boundary && (
                    <span className="rounded-control bg-muted px-2 text-sm">
                      {t('units.boundary')}
                    </span>
                  )}
                </span>
                <Button
                  variant="outline"
                  size="tight"
                  onClick={() => {
                    setEditing(u);
                  }}
                >
                  {t('units.edit', { name: u.name })}
                </Button>
              </li>
            ))}
          </ul>
        </Card>
      )}
      {editing && (
        <EditUnit
          key={editing.id}
          unit={editing}
          units={list}
          onDone={() => {
            setEditing(null);
          }}
        />
      )}
      {list.length > 0 && <AddUnit units={list} />}
    </AdminPage>
  );
}

function AddUnit({ units }: { units: Unit[] }) {
  const { t } = useTranslation();
  const add = useAddUnit();
  const [name, setName] = useState('');
  const [parentId, setParentId] = useState(units[0]?.id ?? '');
  return (
    <form
      className={cardClass}
      onSubmit={(e) => {
        e.preventDefault();
        add.mutate(
          { parentId, name },
          {
            onSuccess: () => {
              setName('');
            },
          },
        );
      }}
    >
      <h2 className={cardTitleClass}>{t('units.add')}</h2>
      <Field label={t('units.name')} value={name} onChange={setName} autoComplete="off" />
      <UnitSelect label={t('units.parent')} units={units} value={parentId} onChange={setParentId} />
      <ErrorMessage error={add.error} />
      <Button type="submit" disabled={add.isPending} className="self-start">
        {t('units.addSubmit')}
      </Button>
    </form>
  );
}

// EditUnit sends only what changed.
function EditUnit({ unit, units, onDone }: { unit: Unit; units: Unit[]; onDone: () => void }) {
  const { t } = useTranslation();
  const change = useChangeUnit();
  const [name, setName] = useState(unit.name);
  const [parentId, setParentId] = useState(unit.parentId ?? '');
  const [boundary, setBoundary] = useState(unit.boundary);
  const heading = useFocusOnOpen<HTMLHeadingElement>();
  const root = unit.parentId === undefined;
  return (
    <form
      className={cardClass}
      onSubmit={(e) => {
        e.preventDefault();
        const changed = {
          ...(name !== unit.name && { name }),
          ...(!root && parentId !== unit.parentId && { parentId }),
          ...(boundary !== unit.boundary && { boundary }),
        };
        if (Object.keys(changed).length === 0) {
          onDone();
          return;
        }
        change.mutate({ id: unit.id, ...changed }, { onSuccess: onDone });
      }}
    >
      <h2 ref={heading} tabIndex={-1} className={cardTitleClass}>
        {t('units.editTitle', { name: unit.name })}
      </h2>
      <Field label={t('units.name')} value={name} onChange={setName} autoComplete="off" />
      {!root && (
        <UnitSelect
          label={t('units.parent')}
          units={units}
          value={parentId}
          onChange={setParentId}
          exclude={unit.id}
        />
      )}
      <label className="flex min-h-11 items-center gap-3">
        <input
          type="checkbox"
          checked={boundary || root}
          disabled={root}
          className={checkClass}
          onChange={(e) => {
            setBoundary(e.target.checked);
          }}
        />
        {t('units.isBoundary')}
      </label>
      <ErrorMessage error={change.error} />
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={change.isPending}>
          {t('units.save')}
        </Button>
        <Button variant="outline" onClick={onDone}>
          {t('units.cancel')}
        </Button>
      </div>
    </form>
  );
}
