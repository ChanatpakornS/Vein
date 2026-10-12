'use client';

import Link from 'next/link';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { dataFileName, fetchMyData, useDigest, useSetDigest } from '../api/account';
import { browser } from '../browser';
import { ErrorMessage } from '../components/ErrorMessage';

// defaultDigestAt is when a digest is sent unless the person picks another
// time (AC-49); the API answers it too, for someone not opted in.
const defaultDigestAt = '18:00';

// AccountScreen is the person's own settings: whether they get the daily
// digest of new open shifts they can request, and at what time, local to
// the organisation (AC-49); and a download of everything Vein holds about
// them, as a JSON file (AC-61). Its colours are role classes only (primary,
// input, background, muted-foreground), never palette steps, so the
// hospital's colours set them in one place; they can take the shared
// Button and Card once those land.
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
    digest: useId(),
    data: useId(),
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
    <section className="flex flex-col gap-6">
      <Link href="/" className="self-start underline">
        {t('account.home')}
      </Link>
      <h1 className="text-xl font-semibold">{t('account.title')}</h1>
      <section aria-labelledby={ids.digest} className="flex flex-col gap-2">
        <h2 id={ids.digest} className="font-semibold">
          {t('account.digest.title')}
        </h2>
        <p className="text-muted-foreground">{t('account.digest.why')}</p>
        <ErrorMessage error={digest.error} />
        {digest.isPending && <p>{t('app.loading')}</p>}
        {digest.data && (
          <form
            className="flex flex-col gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              saveDigest(shown);
            }}
          >
            <div className="flex items-center gap-2">
              <input
                id={ids.optIn}
                type="checkbox"
                checked={shown.subscribed}
                onChange={(e) => {
                  setEdit({ ...shown, subscribed: e.target.checked });
                }}
              />
              <label htmlFor={ids.optIn}>{t('account.digest.optIn')}</label>
            </div>
            <label htmlFor={ids.time}>{t('account.digest.time')}</label>
            <input
              id={ids.time}
              type="time"
              required={shown.subscribed}
              disabled={!shown.subscribed}
              aria-describedby={setDigest.error ? ids.saveError : undefined}
              value={shown.sendAt}
              className="self-start rounded border border-input bg-background px-2 py-1"
              onChange={(e) => {
                setEdit({ ...shown, sendAt: e.target.value });
              }}
            />
            <ErrorMessage id={ids.saveError} error={setDigest.error} />
            {/* The live region is in the page before it has anything to
                say, so a screen reader hears the saved setting. */}
            <div aria-live="polite" className="font-medium">
              {setDigest.isSuccess && !edit && (
                <p role="status">
                  {setDigest.data.subscribed
                    ? t('account.digest.on', { time: setDigest.data.sendAt })
                    : t('account.digest.off')}
                </p>
              )}
            </div>
            <button
              type="submit"
              disabled={setDigest.isPending}
              className="self-start rounded border border-primary bg-primary px-4 py-2 font-semibold text-primary-foreground"
            >
              {t('account.digest.save')}
            </button>
          </form>
        )}
      </section>
      <section aria-labelledby={ids.data} className="flex flex-col gap-2">
        <h2 id={ids.data} className="font-semibold">
          {t('account.data.title')}
        </h2>
        <p className="text-muted-foreground">{t('account.data.why')}</p>
        <ErrorMessage error={download.error} />
        <button
          type="button"
          disabled={download.pending}
          className="self-start rounded border border-input bg-background px-4 py-2"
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
        </button>
      </section>
    </section>
  );
}
