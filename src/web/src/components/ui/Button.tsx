import type { ButtonHTMLAttributes, Ref } from 'react';

export type ButtonVariant = 'primary' | 'secondary' | 'outline' | 'ghost' | 'danger';

export type ButtonSize = 'normal' | 'tight';

const base =
  'inline-flex min-h-11 items-center justify-center gap-2 rounded-control py-2 text-center font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-50 aria-disabled:opacity-50';

// sizes differ only in side padding: tight is for a ghost button beside a
// title or inside a line of text, so its words line up with the text.
const sizes: Record<ButtonSize, string> = { normal: 'px-4', tight: 'px-2' };

const variants: Record<ButtonVariant, string> = {
  primary: 'bg-primary text-primary-foreground hover:bg-primary-hover',
  secondary: 'bg-secondary text-secondary-foreground hover:bg-secondary-hover',
  outline: 'border border-input bg-surface text-foreground hover:bg-muted',
  ghost: 'text-primary hover:bg-accent',
  danger: 'bg-danger text-danger-foreground hover:opacity-90',
};

// buttonClass is a button's look, for a <button> (Button) or for a Link that
// reads as one: primary and secondary are filled in the CI's two colours,
// outline is neutral. One primary action per screen; most others are
// outline or ghost, and secondary is for a second action that must stand
// out beside the primary one. Every variant is at least 44 px tall, a finger's tap on a phone.
// className is for layout only, such as self-start or w-full: a class that
// restyles what the button already sets, such as its padding, loses.
export function buttonClass(
  variant: ButtonVariant = 'primary',
  className = '',
  size: ButtonSize = 'normal',
): string {
  return `${base} ${sizes[size]} ${variants[variant]} ${className}`.trim();
}

// Button is a <button> in one of the theme's variants. It submits a form
// only when given type="submit"; ref reaches the <button>, for focus.
export function Button({
  variant = 'primary',
  size = 'normal',
  className = '',
  type = 'button',
  ...props
}: Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'type'> & {
  variant?: ButtonVariant;
  size?: ButtonSize;
  type?: 'button' | 'submit';
  ref?: Ref<HTMLButtonElement>;
}) {
  return <button type={type} className={buttonClass(variant, className, size)} {...props} />;
}
