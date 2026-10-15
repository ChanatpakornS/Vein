'use client';

import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useRosterExport } from './api';
import { browser } from '@/lib/browser';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Button } from '@/components/ui/Button';

const xlsxType = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';

// RosterExport downloads a published month of a unit as an Excel file, in
// the reader's language (AC-51): each shift with the person who holds it
// after every approved trade, and the person the roster gave it to. It
// names staff, so no copy is kept once it is saved, or not. It sits in the
// roster's status card, so it draws no card of its own.
export function RosterExport({ unitId, month }: { unitId: string; month: string }) {
  const { t, i18n } = useTranslation();
  const download = useRosterExport();
  const [saveFailed, setSaveFailed] = useState(false);
  // busy holds the export from its click, before its pending state is
  // published, so a double click asks for the file once.
  const busy = useRef(false);
  async function save() {
    const lang = i18n.language === 'en' ? 'en' : 'th';
    const got = await download.mutateAsync({ unitId, month, lang }).catch(() => null);
    if (!got) {
      return;
    }
    try {
      browser.save(got.fileName, got.file, xlsxType);
    } catch {
      setSaveFailed(true);
    } finally {
      download.reset();
    }
  }
  return (
    <div className="flex flex-col gap-3">
      <ErrorMessage error={download.error} />
      {saveFailed && (
        <p role="alert" className="font-medium text-danger">
          {t('roster.exportNotSaved')}
        </p>
      )}
      <Button
        variant="outline"
        disabled={download.isPending}
        className="self-start"
        onClick={() => {
          if (busy.current) {
            return;
          }
          busy.current = true;
          setSaveFailed(false);
          void save().finally(() => {
            busy.current = false;
          });
        }}
      >
        {t('roster.export')}
      </Button>
    </div>
  );
}
