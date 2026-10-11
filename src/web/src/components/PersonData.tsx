'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { dataFileName, fetchPersonData } from '../api/account';
import { useErasePerson, type PersonDetail } from '../api/admin';
import { browser } from '../browser';
import { ErrorMessage } from './ErrorMessage';

// PersonData answers a person's request about their data (AC-61): it
// downloads everything Vein holds about them as a JSON file, to hand them,
// and once they are inactive, erases it, after the admin confirms that
// erasing cannot be undone. An erased person is said to be so. It shows the
// error of its latest action only. Its buttons use role classes, so they
// can take the shared Button once that lands.
export function PersonData({ person }: { person: PersonDetail }) {
  const { t } = useTranslation();
  const erase = useErasePerson();
  const [sure, setSure] = useState(false);
  const [download, setDownload] = useState<{ pending: boolean; error: unknown }>({
    pending: false,
    error: null,
  });
  const ids = { title: useId(), sure: useId() };
  return (
    <section aria-labelledby={ids.title} className="flex flex-col gap-2">
      <h3 id={ids.title} className="font-medium">
        {t('people.data.title')}
      </h3>
      <ErrorMessage error={download.error ?? erase.error} />
      <button
        type="button"
        disabled={download.pending}
        className="self-start rounded border border-input bg-background px-3 py-1 disabled:opacity-50"
        onClick={() => {
          erase.reset();
          setDownload({ pending: true, error: null });
          fetchPersonData(person.id).then(
            (data) => {
              try {
                browser.saveText(
                  dataFileName(data),
                  JSON.stringify(data, null, 2),
                  'application/json',
                );
                setDownload({ pending: false, error: null });
              } catch (error: unknown) {
                setDownload({ pending: false, error });
              }
            },
            (error: unknown) => {
              setDownload({ pending: false, error });
            },
          );
        }}
      >
        {t('people.data.download')}
      </button>
      {person.erased ? (
        <p role="status">{t('people.data.erased')}</p>
      ) : person.active ? (
        <p className="text-muted-foreground">{t('people.data.deactivateFirst')}</p>
      ) : (
        <>
          <div className="flex items-start gap-2">
            <input
              id={ids.sure}
              type="checkbox"
              className="mt-1"
              checked={sure}
              onChange={(e) => {
                setSure(e.target.checked);
              }}
            />
            <label htmlFor={ids.sure}>{t('people.data.sure')}</label>
          </div>
          <button
            type="button"
            disabled={!sure || erase.isPending}
            className="self-start rounded border border-destructive px-3 py-1 font-semibold text-destructive disabled:opacity-50"
            onClick={() => {
              setDownload({ pending: false, error: null });
              erase.mutate(person.id);
            }}
          >
            {t('people.data.erase')}
          </button>
        </>
      )}
    </section>
  );
}
