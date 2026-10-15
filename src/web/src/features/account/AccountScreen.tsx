'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { dataFileName } from '@/lib/api/files';
import { fetchMyData, useDigest, useSetDigest } from './api';
import { browser } from '@/lib/browser';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { checkClass, controlClass, labelClass } from '@/components/ui/controls';
import { Notice } from '@/components/ui/Notice';
import { Screen } from '@/components/ui/Screen';

// defaultDigestAt is when a digest is sent unless the person picks another
// time (AC-49); the API answers it too, for someone not opted in.
const defaultDigestAt = '18:00';

// AccountScreen is the person's own settings: whether they get the daily
// digest of new open shifts they can request, and at what time, local to
// the organisation (AC-49); and a download of everything Vein holds about
// them, as a JSON file (AC-61). Each is a card of its own.
export function AccountScreen() {
  const { t } = useTranslation();
  const digest = useDigest();
  const setDigest = useSetDigest();
  const [edit, setEdit] = useState<{ subscribed: boolean; sendAt: string } | null>(null);
  const [download, setDownload] = useState<{ pending: boolean; error: unknown }>({
    pending: false,
    error: null,
  });
  const ids = {
    optIn: useId(),
    time: useId(),
    saveError: useId(),
  };
  const shown = edit ?? {
    subscribed: digest.data?.subscribed ?? false,
    sendAt: digest.data?.sendAt ?? defaultDigestAt,
  };
  const saveDigest = (next: { subscribed: boolean; sendAt: string }) => {
    setEdit(next);
    // Opting out needs no time: the API ignores one.
    setDigest.mutate(next.subscribed ? next : { subscribed: false }, {
      onSuccess: () => {
        setEdit(null);
      },
    });
  };
  return (
    <Screen back={{ href: '/', label: t('account.home') }} title={t('account.title')}>
      <Card title={t('account.digest.title')}>
        <p className="text-muted-foreground">{t('account.digest.why')}</p>
        <ErrorMessage error={digest.error} />
        {digest.isPending && <p className="text-muted-foreground">{t('app.loading')}</p>}
        {digest.data && (
          <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault();
              saveDigest(shown);
            }}
          >
            {/* The label is the row's tap target, at least 44 px tall. */}
            <div className="flex items-start gap-3">
              <input
                id={ids.optIn}
                type="checkbox"
                checked={shown.subscribed}
                className={`${checkClass} mt-3`}
                onChange={(e) => {
                  setEdit({ ...shown, subscribed: e.target.checked });
                }}
              />
              <label htmlFor={ids.optIn} className="min-h-11 min-w-0 flex-1 py-2">
                {t('account.digest.optIn')}
              </label>
            </div>
            <div className="flex flex-col gap-1">
              <label htmlFor={ids.time} className={labelClass}>
                {t('account.digest.time')}
              </label>
              <input
                id={ids.time}
                type="time"
                required={shown.subscribed}
                disabled={!shown.subscribed}
                aria-describedby={setDigest.error ? ids.saveError : undefined}
                value={shown.sendAt}
                className={`${controlClass} self-start tabular-nums`}
                onChange={(e) => {
                  setEdit({ ...shown, sendAt: e.target.value });
                }}
              />
            </div>
            <ErrorMessage id={ids.saveError} error={setDigest.error} />
            {/* The live region is in the page before it has anything to
                say, so a screen reader hears the saved setting. */}
            <div aria-live="polite" className="font-medium">
              {setDigest.isSuccess && !edit && (
                <Notice tone="success" role="status">
                  {setDigest.data.subscribed
                    ? t('account.digest.on', { time: setDigest.data.sendAt })
                    : t('account.digest.off')}
                </Notice>
              )}
            </div>
            <Button type="submit" disabled={setDigest.isPending} className="self-start">
              {t('account.digest.save')}
            </Button>
          </form>
        )}
      </Card>
      <Card title={t('account.data.title')}>
        <p className="text-muted-foreground">{t('account.data.why')}</p>
        <ErrorMessage error={download.error} />
        <Button
          variant="outline"
          disabled={download.pending}
          className="self-start"
          onClick={() => {
            setDownload({ pending: true, error: null });
            // A failure to read the data or to save the file, such as a
            // browser that blocks the download, is shown either way.
            fetchMyData()
              .then((data) => {
                browser.saveText(
                  dataFileName(data),
                  JSON.stringify(data, null, 2),
                  'application/json',
                );
                setDownload({ pending: false, error: null });
              })
              .catch((error: unknown) => {
                setDownload({ pending: false, error });
              });
          }}
        >
          {t('account.data.download')}
        </Button>
      </Card>
    </Screen>
  );
}
