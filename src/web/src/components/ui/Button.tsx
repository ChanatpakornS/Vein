import type { ButtonHTMLAttributes } from 'react';

export type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger';

const base =
  'inline-flex min-h-11 items-center justify-center gap-2 rounded-control px-4 py-2 text-center font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-50';

const variants: Record<ButtonVariant, string> = {
  primary: 'bg-primary text-primary-foreground hover:bg-primary-hover',
  secondary: 'border border-input bg-surface text-foreground hover:bg-muted',
  ghost: 'text-primary hover:bg-accent',
  danger: 'bg-danger text-primary-foreground hover:opacity-90',
};

// buttonClass is a button's look, for a <button> (Button) or for a Link that
// reads as one. One primary action per screen; the rest are secondary or
// ghost. Every variant is at least 44 px tall, a finger's tap on a phone.
// className is for layout only, such as self-start or w-full.
export function buttonClass(variant: ButtonVariant = 'primary', className = ''): string {
  return `${base} ${variants[variant]} ${className}`.trim();
}

// Button is a <button> in one of the theme's variants. It submits a form
// only when given type="submit".
export function Button({
  variant = 'primary',
  className = '',
  type = 'button',
  ...props
}: Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'type'> & {
  variant?: ButtonVariant;
  type?: 'button' | 'submit';
}) {
  return <button type={type} className={buttonClass(variant, className)} {...props} />;
}
