import type { ReactNode } from 'react';

// FieldError says what is wrong, in the danger colour, and is announced as
// it appears: under a field, which names it by id in its
// aria-describedby, or in place of what cannot be shown. An API refusal is
// ErrorMessage instead.
export function FieldError(props: { id?: string; children: ReactNode }) {
  return (
    <p id={props.id} role="alert" className="font-medium text-danger">
      {props.children}
    </p>
  );
}
