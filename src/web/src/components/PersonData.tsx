'use client';

import { useMutation } from '@tanstack/react-query';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { dataFileName, fetchPersonData } from '../api/account';
import { useErasePerson, type PersonDetail } from '../api/admin';
import { browser } from '../browser';
import { ErrorMessage } from './ErrorMessage';

// PersonData answers a person's request about their data (AC-61): it
// downloads everything Vein holds about them as a JSON file, to hand them,
// and once they are inactive, erases it, after the admin confirms that
// erasing cannot be undone. The confirmation holds for one try only, and
// is forgotten whenever the person is switched on or off. An erased person
// is said to be so, and focus moves there after erasing. It shows the error
// of its latest action only. Its buttons use role classes, so they can take
// the shared Button once that lands.
export function PersonData({ person }: { person: PersonDetail }) {
  const { t } = useTranslation();
  const erase = useErasePerson();
  const download = useSavePersonData();
  const [sure, setSure] = useState(false);
  // latest is the action whose error is shown.
  const [latest, setLatest] = useState<'download' | 'erase' | null>(null);
  // busy holds each action from its click, before its pending state is
  // published, so a double click runs it once.
  const busy = useRef({ download: false, erase: false });
  const state = `${String(person.active)} ${String(person.erased)}`;
  const [stateSeen, setStateSeen] = useState(state);
  if (stateSeen !== state) {
    setStateSeen(state);
    setSure(false);
  }
  // focusErased moves focus to the erased status once it appears after an
  // erasure, as the focused Erase button is gone by then.
  const focusErased = useRef(false);
  const ids = { title: useId(), sure: useId() };
  const error = latest === 'download' ? download.error : latest === 'erase' ? erase.error : null;
  return (
    <section aria-labelledby={ids.title} className="flex flex-col gap-2">
      <h3 id={ids.title} className="font-medium">
        {t('people.data.title')}
      </h3>
      <ErrorMessage error={error} />
      <button
        type="button"
        disabled={download.isPending}
        className="self-start rounded border border-input bg-background px-3 py-1 disabled:opacity-50"
        onClick={() => {
          if (busy.current.download) {
            return;
          }
          busy.current.download = true;
          setLatest('download');
          download.mutate(person.id, {
            onSettled: () => {
              busy.current.download = false;
            },
          });
        }}
      >
        {t('people.data.download')}
      </button>
      {person.erased ? (
        <p
          ref={(el) => {
            if (el && focusErased.current) {
              focusErased.current = false;
              el.focus();
            }
          }}
          tabIndex={-1}
          role="status"
        >
          {t('people.data.erased')}
        </p>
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
              if (busy.current.erase) {
                return;
              }
              busy.current.erase = true;
              setLatest('erase');
              focusErased.current = true;
              erase.mutate(person.id, {
                onError: () => {
                  focusErased.current = false;
                },
                onSettled: () => {
                  busy.current.erase = false;
                  setSure(false);
                },
              });
            }}
          >
            {t('people.data.erase')}
          </button>
        </>
      )}
    </section>
  );
}

// useSavePersonData reads person id's data and saves it as a JSON file named
// for their staff ID and the Bangkok day. Nothing is kept once it is saved,
// or not: gcTime 0 drops the mutation at once, and it returns nothing.
function useSavePersonData() {
  return useMutation({
    gcTime: 0,
    mutationFn: async (id: string) => {
      const data = await fetchPersonData(id);
      browser.saveText(dataFileName(data), JSON.stringify(data, null, 2), 'application/json');
    },
  });
}
