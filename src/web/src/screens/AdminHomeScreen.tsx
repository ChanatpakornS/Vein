'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { stepPages, useMarkStep, useSetup } from '../api/admin';
import { ApiError } from '../api/client';
import { ErrorMessage } from '../components/ErrorMessage';
import { Button } from '../components/ui/Button';
import { Card, cardList } from '../components/ui/Card';
import { Screen } from '../components/ui/Screen';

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
    <Screen back={{ href: '/', label: t('admin.home') }} title={t('admin.title')}>
      {setup.isPending && <p className="text-muted-foreground">{t('app.loading')}</p>}
      <ErrorMessage error={setup.error ?? mark.error} />
      {setup.data && (
        <Card>
          <p className="text-muted-foreground">
            {t('admin.progress', { done, total: steps.length })}
          </p>
          <ol className={cardList}>
            {steps.map((s, i) => (
              <li
                key={s.step}
                className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 px-4 py-3"
              >
                <span className="flex min-w-0 flex-col">
                  <Link
                    href={stepPages[s.step]}
                    className="font-medium text-primary underline-offset-4 hover:underline"
                  >
                    {i + 1}. {t(`admin.steps.${s.step}`)}
                  </Link>
                  <span className={`text-sm ${s.done ? 'text-success' : 'text-muted-foreground'}`}>
                    {t(s.done ? 'admin.done' : 'admin.open')}
                  </span>
                </span>
                <Button
                  variant={s.done ? 'ghost' : 'outline'}
                  size="tight"
                  disabled={mark.isPending}
                  onClick={() => {
                    mark.mutate({ step: s.step, done: !s.done });
                  }}
                >
                  {t(s.done ? 'admin.reopen' : 'admin.markDone', {
                    step: t(`admin.steps.${s.step}`),
                  })}
                </Button>
              </li>
            ))}
          </ol>
        </Card>
      )}
    </Screen>
  );
}
