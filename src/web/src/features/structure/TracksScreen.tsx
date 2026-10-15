'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useAddTrack } from './api';
import { useTracks } from '@/lib/api/reference';
import { AdminPage } from '@/components/ui/AdminPage';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Field } from '@/components/ui/Field';
import { Button } from '@/components/ui/Button';
import { Card, cardClass, cardTitleClass } from '@/components/ui/Card';
import { controlClass, labelClass } from '@/components/ui/controls';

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
      {tracks.isPending && <p className="text-muted-foreground">{t('app.loading')}</p>}
      <ErrorMessage error={tracks.error} />
      {tracks.data?.length === 0 && <p className="text-muted-foreground">{t('tracks.empty')}</p>}
      {tracks.data?.map((track) => (
        <Card key={track.id} title={track.name}>
          <ol className="list-decimal pl-6 marker:text-muted-foreground">
            {track.ranks.map((r) => (
              <li key={r.id}>{r.name}</li>
            ))}
          </ol>
        </Card>
      ))}
      <form
        className={cardClass}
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
        <h2 className={cardTitleClass}>{t('tracks.add')}</h2>
        <Field label={t('tracks.name')} value={name} onChange={setName} autoComplete="off" />
        <div className="flex flex-col gap-1">
          <label htmlFor={ranksId} className={labelClass}>
            {t('tracks.ranks')}
          </label>
          <textarea
            id={ranksId}
            value={ranks}
            rows={5}
            required
            className={controlClass}
            onChange={(e) => {
              setRanks(e.target.value);
            }}
          />
        </div>
        <ErrorMessage error={add.error} />
        <Button type="submit" disabled={add.isPending} className="self-start">
          {t('tracks.addSubmit')}
        </Button>
      </form>
    </AdminPage>
  );
}
