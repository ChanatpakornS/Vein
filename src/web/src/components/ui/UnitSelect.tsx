'use client';

import { useId, type Ref } from 'react';
import { withDepth } from '@/lib/api/reference';
import type { Unit } from '@/lib/api/types';
import { controlClass, labelClass } from './controls';

// UnitSelect picks a unit of the tree, each indented by its depth with
// non-breaking spaces, which an option keeps where it collapses others. With
// none, it offers an empty choice first, labelled none, whose value is ''.
// When invalid, it says so, described by the element describedBy names.
// ref is the select, which a form may focus.
export function UnitSelect({
  ref,
  ...props
}: {
  label: string;
  units: Unit[];
  value: string;
  onChange: (id: string) => void;
  none?: string;
  exclude?: string;
  invalid?: boolean;
  describedBy?: string;
  ref?: Ref<HTMLSelectElement>;
}) {
  const id = useId();
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className={labelClass}>
        {props.label}
      </label>
      <select
        id={id}
        ref={ref}
        value={props.value}
        aria-invalid={props.invalid || undefined}
        aria-describedby={props.describedBy}
        className={controlClass}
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
