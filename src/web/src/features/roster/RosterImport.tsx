'use client';

import { useQueryClient } from '@tanstack/react-query';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { ShiftType } from '@/lib/api/types';
import { ApiError } from '@/lib/api/client';
import {
  maxRosterFileBytes,
  rosterKeys,
  useApplyImport,
  usePreviewImport,
  useRosterTemplate,
} from './api';
import type { ImportedShift, Roster, RosterProblem } from '@/lib/api/types';
import { browser } from '@/lib/browser';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { labelClass } from '@/components/ui/controls';
import { Notice } from '@/components/ui/Notice';
import { formatDate } from '@/lib/i18n/format';

const xlsxType = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';

// RosterImport is a Roster Manager's way to fill a month from Excel
// (AC-13): download the month's template, a row per member of the unit
// filled in with the shifts the roster has; then check a file, which shows
// what it would remove, the removals of people who are no longer members
// first, the traded and open shifts it would change, which stay as they are
// (AC-16), the rows and days it leaves out and why, and what it would add;
// and only then import it, exactly the file that was checked. A file that
// would change nothing says so rather than offer an import, and so does a
// check of another revision than the roster shown, or one the API refused
// as stale: the file is checked again instead. A check of a later revision
// reloads the roster. The roster reloads after every import, while which
// the import waits.
export function RosterImport({
  roster,
  types,
  reloading,
}: {
  roster: Roster;
  types: ShiftType[];
  reloading: boolean;
}) {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const client = useQueryClient();
  const template = useRosterTemplate();
  const preview = usePreviewImport();
  const apply = useApplyImport();
  const [file, setFile] = useState<File | null>(null);
  const [saveFailed, setSaveFailed] = useState(false);
  const fileId = useId();
  const tooLargeId = useId();
  const tooLarge = file !== null && file.size > maxRosterFileBytes;
  const input = { unitId: roster.unitId, month: roster.month };
  const personOf = new Map(roster.people.map((p) => [p.id, p]));
  const codeOf = new Map(types.map((st) => [st.id, st.code]));
  // A holder the roster does not list is unknown, not a former member.
  const former = (s: ImportedShift) =>
    s.holderId !== undefined && personOf.get(s.holderId)?.member === false;
  const holderName = (holderId: string | undefined) => {
    if (!holderId) {
      return t('roster.openShift');
    }
    const p = personOf.get(holderId);
    if (!p) {
      return t('roster.unknownPerson');
    }
    return p.member ? p.name : t('roster.formerMember', { name: p.name });
  };
  const shiftText = (s: ImportedShift) =>
    t('roster.importShift', {
      name: holderName(s.holderId),
      date: formatDate(s.date, lng),
      code: codeOf.get(s.shiftTypeId) ?? '?',
    });
  // problemText names a problem in words; one this app does not know yet
  // is named in general words, never by its raw code.
  const problemText = (p: RosterProblem) =>
    t('roster.problem', {
      line: p.line,
      column: p.column || t('roster.wholeRow'),
      text: t(
        i18n.exists(`roster.problems.${p.code}`)
          ? `roster.problems.${p.code}`
          : 'roster.problems.other',
      ),
    });
  const staleError = apply.error instanceof ApiError && apply.error.code === 'roster_stale';
  const checked = preview.data;
  // The file the check was made of: the one an import sends.
  const checkedFile = preview.variables?.file;
  const changes = checked ? checked.addedCount + checked.removedCount : 0;
  // The removals of people who are no longer members come first: a file
  // has no row for them, so it removes their shifts (open question 8). The
  // API lists them first too, before it cuts the list short.
  const removed = checked
    ? [...checked.removed.filter(former), ...checked.removed.filter((s) => !former(s))]
    : [];
  // downloadTemplate fetches the month's template and saves it, even if the
  // screen has moved to another month meanwhile: it was asked for. The
  // template names staff, so no copy of it is kept, whether it was saved or
  // not; a refused fetch shows as template.error.
  async function downloadTemplate() {
    const got = await template.mutateAsync(input).catch(() => null);
    if (!got) {
      return;
    }
    try {
      browser.save(got.fileName, got.file, xlsxType);
    } catch {
      setSaveFailed(true);
    } finally {
      template.reset();
    }
  }
  return (
    <Card title={t('roster.importTitle')}>
      <p className="text-sm text-muted-foreground">{t('roster.importHint')}</p>
      <ErrorMessage error={template.error} />
      {saveFailed && (
        <p role="alert" className="font-medium text-danger">
          {t('roster.templateNotSaved')}
        </p>
      )}
      <Button
        variant="outline"
        disabled={template.isPending}
        className="self-start"
        onClick={() => {
          setSaveFailed(false);
          void downloadTemplate();
        }}
      >
        {t('roster.template')}
      </Button>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (file && !tooLarge) {
            apply.reset();
            preview.mutate(
              { ...input, file },
              {
                onSuccess: (got) => {
                  if (got.revision > roster.revision) {
                    // The roster shown is behind the one checked.
                    void client.invalidateQueries({ queryKey: rosterKeys.all });
                  }
                },
              },
            );
          }
        }}
      >
        <div className="flex flex-col gap-1">
          <label htmlFor={fileId} className={labelClass}>
            {t('roster.file')}
          </label>
          {/* The file picker keeps its native look; its button reads as an outline one. */}
          <input
            id={fileId}
            type="file"
            accept={`.xlsx,${xlsxType}`}
            aria-invalid={tooLarge || undefined}
            aria-describedby={tooLarge ? tooLargeId : undefined}
            className="min-w-0 text-base file:me-3 file:min-h-11 file:cursor-pointer file:rounded-control file:border file:border-input file:bg-surface file:px-4 file:font-medium file:text-foreground file:transition-colors hover:file:bg-muted"
            onChange={(e) => {
              setFile(e.target.files?.[0] ?? null);
              // The last check or import was about the last file.
              preview.reset();
              apply.reset();
            }}
          />
          {tooLarge && (
            <p id={tooLargeId} role="alert" className="font-medium text-danger">
              {t('roster.fileTooLarge', { mb: Math.floor(maxRosterFileBytes / 1_000_000) })}
            </p>
          )}
        </div>
        <ErrorMessage error={preview.error} scope="roster.errors" />
        {staleError && (
          <p role="alert" className="font-medium text-danger">
            {t('roster.importStale')}
          </p>
        )}
        <Button
          type="submit"
          variant="outline"
          disabled={!file || tooLarge || preview.isPending || apply.isPending}
          className="self-start"
        >
          {t('roster.check')}
        </Button>
      </form>
      {checked && (
        <section
          aria-label={t('roster.preview')}
          className="flex flex-col gap-3 border-t border-border pt-4"
        >
          <p aria-live="polite" className="font-medium">
            {t('roster.previewCounts', {
              added: checked.addedCount,
              removed: checked.removedCount,
              kept: checked.kept,
            })}
          </p>
          <Listed
            title={t('roster.toRemove')}
            count={checked.removedCount}
            items={removed.map(shiftText)}
          />
          <Listed
            title={t('roster.conflictsTitle')}
            count={checked.conflictCount}
            items={checked.conflicts.map(shiftText)}
            className="text-warning"
          />
          <Listed
            title={t('roster.problemsTitle', { count: checked.problemCount })}
            count={checked.problemCount}
            items={checked.problems.map(problemText)}
            className="text-danger"
          />
          <Listed
            title={t('roster.toAdd')}
            count={checked.addedCount}
            items={checked.added.map(shiftText)}
          />
          {changes === 0 ? (
            <p>{t('roster.nothingToImport')}</p>
          ) : roster.revision !== checked.revision ? (
            <p>{t('roster.checkAgain')}</p>
          ) : (
            <>
              {!staleError && <ErrorMessage error={apply.error} scope="roster.errors" />}
              <Button
                disabled={!checkedFile || apply.isPending || reloading}
                className="self-start"
                onClick={() => {
                  if (!checkedFile) {
                    return;
                  }
                  apply.mutate(
                    {
                      ...input,
                      file: checkedFile,
                      revision: checked.revision,
                      planFingerprint: checked.planFingerprint,
                    },
                    {
                      onSuccess: () => {
                        preview.reset();
                      },
                      onError: (err) => {
                        if (err instanceof ApiError && err.code === 'roster_stale') {
                          // This check can no longer be imported.
                          preview.reset();
                        }
                      },
                    },
                  );
                }}
              >
                {t('roster.apply')}
              </Button>
            </>
          )}
        </section>
      )}
      {apply.data && (
        <Notice tone="success" role="status">
          {t('roster.imported', {
            added: apply.data.addedCount,
            removed: apply.data.removedCount,
            kept: apply.data.kept,
          })}
        </Notice>
      )}
    </Card>
  );
}

// Listed lists what an import does under title: items, the first of count
// in all, and how many more there are. It shows nothing when count is 0.
function Listed({
  title,
  count,
  items,
  className = '',
}: {
  title: string;
  count: number;
  items: string[];
  className?: string;
}) {
  const { t } = useTranslation();
  if (count === 0) {
    return null;
  }
  return (
    <div className="flex flex-col gap-1">
      <h3 className="font-semibold">{title}</h3>
      <ul className={`list-disc ps-6 ${className}`}>
        {items.map((text, i) => (
          <li key={`${String(i)}-${text}`}>{text}</li>
        ))}
      </ul>
      {count > items.length && (
        <p className={className}>{t('roster.more', { count: count - items.length })}</p>
      )}
    </div>
  );
}
