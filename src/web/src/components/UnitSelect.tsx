'use client';

import { useId } from 'react';
import { withDepth, type Unit } from '../api/admin';

// UnitSelect picks a unit of the tree, each indented by its depth with
// non-breaking spaces, which an option keeps where it collapses others. With
// none, it offers an empty choice first, labelled none, whose value is ''.
export function UnitSelect(props: {
  label: string;
  units: Unit[];
  value: string;
  onChange: (id: string) => void;
  none?: string;
  exclude?: string;
}) {
  const id = useId();
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="font-medium">
        {props.label}
      </label>
      <select
        id={id}
        value={props.value}
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          props.onChange(e.target.value);
        }}
      >
        {props.none !== undefined && <option value="">{props.none}</option>}
        {withDepth(props.units)
          .filter((u) => u.id !== props.exclude)
          .map((u) => (
            <option key={u.id} value={u.id}>
              {'\u00a0\u00a0'.repeat(u.depth) + u.name}
            </option>
          ))}
      </select>
    </div>
  );
}
