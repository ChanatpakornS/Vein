'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useAddTrack, useTracks } from '../api/admin';
import { AdminPage } from '../components/AdminPage';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';

// TracksScreen lists the tracks, each with its ranks from the lowest to the
// highest, and defines a track with ordered ranks, one per line (AC-03).
// Ranks compare only within their track.
export function TracksScreen() {
  const { t } = useTranslation();
  const tracks = useTracks();
  const add = useAddTrack();
  const [name, setName] = useState('');
  const [ranks, setRanks] = useState('');
  const ranksId = useId();
  return (
    <AdminPage title={t('tracks.title')}>
      {tracks.isPending && <p>{t('app.loading')}</p>}
      <ErrorMessage error={tracks.error} />
      {tracks.data?.length === 0 && <p>{t('tracks.empty')}</p>}
      {tracks.data?.map((track) => (
        <section key={track.id} className="rounded border border-border p-3">
          <h2 className="font-semibold">{track.name}</h2>
          <ol className="list-decimal pl-6">
            {track.ranks.map((r) => (
              <li key={r.id}>{r.name}</li>
            ))}
          </ol>
        </section>
      ))}
      <form
        className="flex flex-col gap-3 rounded border border-border p-3"
        onSubmit={(e) => {
          e.preventDefault();
          const list = ranks
            .split('\n')
            .map((r) => r.trim())
            .filter(Boolean);
          add.mutate(
            { name, ranks: list },
            {
              onSuccess: () => {
                setName('');
                setRanks('');
              },
            },
          );
        }}
      >
        <h2 className="font-semibold">{t('tracks.add')}</h2>
        <Field label={t('tracks.name')} value={name} onChange={setName} autoComplete="off" />
        <label htmlFor={ranksId} className="font-medium">
          {t('tracks.ranks')}
        </label>
        <textarea
          id={ranksId}
          value={ranks}
          rows={5}
          required
          className="rounded border border-input px-3 py-2"
          onChange={(e) => {
            setRanks(e.target.value);
          }}
        />
        <ErrorMessage error={add.error} />
        <button
          type="submit"
          disabled={add.isPending}
          className="self-start rounded bg-primary px-4 py-2 text-primary-foreground hover:bg-primary-hover"
        >
          {t('tracks.addSubmit')}
        </button>
      </form>
    </AdminPage>
  );
}
