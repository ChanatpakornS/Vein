'use client';

import { useId } from 'react';

// Field is a labelled text input.
export function Field(props: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  type?: 'text' | 'password';
  autoComplete: string;
  hint?: string;
}) {
  const id = useId();
  const hintId = useId();
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="font-medium">
        {props.label}
      </label>
      <input
        id={id}
        type={props.type ?? 'text'}
        value={props.value}
        autoComplete={props.autoComplete}
        aria-describedby={props.hint ? hintId : undefined}
        required
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          props.onChange(e.target.value);
        }}
      />
      {props.hint && (
        <p id={hintId} className="text-sm text-slate-600">
          {props.hint}
        </p>
      )}
    </div>
  );
}
