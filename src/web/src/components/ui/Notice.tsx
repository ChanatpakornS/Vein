import type { ReactNode } from 'react';

export type NoticeTone = 'info' | 'success' | 'warning' | 'danger';

const tones: Record<NoticeTone, string> = {
  info: 'bg-secondary-soft text-foreground',
  success: 'bg-success-soft text-success',
  warning: 'bg-warning-soft text-warning',
  danger: 'bg-danger-soft text-danger',
};

// Notice is a short message in a tinted box: info for a prompt, success for
// a done thing, warning and danger for a problem. The tone is never the
// only signal: the words say what it is. role is for a message that
// arrives after a change: alert for a refusal or a problem, status for a
// thing done; not for one on load.
export function Notice({
  tone = 'info',
  role,
  children,
}: {
  tone?: NoticeTone;
  role?: 'alert' | 'status';
  children: ReactNode;
}) {
  return (
    <p role={role} className={`rounded-control px-4 py-3 ${tones[tone]}`}>
      {children}
    </p>
  );
}
