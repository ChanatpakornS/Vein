'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { stepPages, useMarkStep, useSetup } from '../api/admin';
import { ApiError } from '../api/client';
import { ErrorMessage } from '../components/ErrorMessage';

// AdminHomeScreen is admin home: the setup checklist, tree → tracks and
// ranks → shift types → people → roles → rules → settings, each with its
// completion state and a link to its screen. The Org Admin marks a step
// done, and can reopen any step (AC-07). A person the API refuses sees only
// the refusal.
export function AdminHomeScreen() {
  const { t } = useTranslation();
  const setup = useSetup();
  const mark = useMarkStep();
  const steps = setup.data?.steps ?? [];
  const done = steps.filter((s) => s.done).length;
  if (setup.error instanceof ApiError && setup.error.status === 403) {
    return <ErrorMessage error={setup.error} />;
  }
  return (
    <section className="flex flex-col gap-4">
      <h1 className="text-xl font-semibold">{t('admin.title')}</h1>
      {setup.isPending && <p>{t('app.loading')}</p>}
      <ErrorMessage error={setup.error ?? mark.error} />
      {setup.data && <p>{t('admin.progress', { done, total: steps.length })}</p>}
      <ol className="flex flex-col gap-2">
        {steps.map((s, i) => (
          <li
            key={s.step}
            className="flex flex-wrap items-center justify-between gap-2 rounded border border-slate-300 p-3"
          >
            <Link href={stepPages[s.step]} className="font-medium underline">
              {i + 1}. {t(`admin.steps.${s.step}`)}
            </Link>
            <span className="flex items-center gap-2">
              <span className={s.done ? 'text-green-800' : 'text-slate-600'}>
                {t(s.done ? 'admin.done' : 'admin.open')}
              </span>
              <button
                type="button"
                disabled={mark.isPending}
                className="rounded border border-slate-400 px-3 py-1"
                onClick={() => {
                  mark.mutate({ step: s.step, done: !s.done });
                }}
              >
                {t(s.done ? 'admin.reopen' : 'admin.markDone', {
                  step: t(`admin.steps.${s.step}`),
                })}
              </button>
            </span>
          </li>
        ))}
      </ol>
    </section>
  );
}
