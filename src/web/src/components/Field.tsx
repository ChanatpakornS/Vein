'use client';

import { useId, type Ref } from 'react';

// Field is a labelled text input. An invalid field says so with
// aria-invalid and names the message that says why, errorId, in its
// description after its hint.
export function Field({
  ref,
  ...props
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  type?: 'text' | 'password';
  autoComplete: string;
  hint?: string;
  invalid?: boolean;
  errorId?: string;
  ref?: Ref<HTMLInputElement>;
}) {
  const id = useId();
  const hintId = useId();
  const describedBy = [props.hint ? hintId : '', props.invalid ? (props.errorId ?? '') : '']
    .filter(Boolean)
    .join(' ');
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="font-medium">
        {props.label}
      </label>
      <input
        id={id}
        ref={ref}
        type={props.type ?? 'text'}
        value={props.value}
        autoComplete={props.autoComplete}
        aria-invalid={props.invalid ? true : undefined}
        aria-describedby={describedBy || undefined}
        required
        className="min-h-11 rounded-control border border-input bg-surface px-3 py-2 text-base aria-invalid:border-2 aria-invalid:border-danger"
        onChange={(e) => {
          props.onChange(e.target.value);
        }}
      />
      {props.hint && (
        <p id={hintId} className="text-sm text-muted-foreground">
          {props.hint}
        </p>
      )}
    </div>
  );
}
