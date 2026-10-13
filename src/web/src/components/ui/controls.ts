// The look of a form control a screen writes itself, where Field does not
// fit: controlClass for a text input, a number, a date, a select or a
// textarea; labelClass for its label; checkClass for a checkbox or a radio.
// Every control is 44 px tall at least, with 16 px text, so iOS does not
// zoom. A class added beside them is for layout only, such as w-24.
export const controlClass =
  'min-h-11 rounded-control border border-input bg-surface px-3 py-2 text-base aria-invalid:border-2 aria-invalid:border-danger disabled:opacity-50';

export const labelClass = 'font-medium';

export const checkClass = 'size-5 shrink-0 accent-primary';
