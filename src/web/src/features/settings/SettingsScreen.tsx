'use client';

import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useConnectLine, useDisconnectLine, useSaveSettings } from './api';
import { useSettings } from '@/lib/api/reference';
import type { Settings } from '@/lib/api/types';
import { ApiError } from '@/lib/api/client';
import { AdminPage } from '@/components/ui/AdminPage';
import { ErrorMessage } from '@/components/ui/ErrorMessage';
import { Field } from '@/components/ui/Field';
import { Button, buttonClass } from '@/components/ui/Button';
import { cardClass, cardTitleClass } from '@/components/ui/Card';
import { controlClass, labelClass } from '@/components/ui/controls';
import { Notice } from '@/components/ui/Notice';
import { useFocusOnOpen } from '@/lib/useFocusOnOpen';
import { languages, type Language } from '@/lib/i18n';

// An Action is a change the screen makes, as far as showing only the latest
// one's refusal or result needs it.
type Action = { isError: boolean; isSuccess: boolean; reset: () => void };

// SettingsScreen sets the trade cutoff in hours (24 by default) and the
// default language (Thai by default), and connects, changes or disconnects
// the organisation's LINE Official Account (AC-08). LINE's secret and token
// are sent once and never shown again. A new channel, or none, clears the
// staff's LINE links, and the screen says so before the admin goes ahead.
// Only an Org Admin of the root may read or change settings; anyone else is
// told so instead of shown a form. While one change is on its way, none of
// the others can be sent.
export function SettingsScreen() {
  const { t } = useTranslation();
  const settings = useSettings();
  const save = useSaveSettings();
  const connect = useConnectLine();
  const disconnect = useDisconnectLine();
  // lineSaved says LINE was connected: the connect mutation is reset as soon
  // as the API answers, so its secret and token are not kept, and the
  // screen keeps the outcome instead.
  const [lineSaved, setLineSaved] = useState(false);
  const busy = save.isPending || connect.isPending || disconnect.isPending;
  const forbidden = settings.error instanceof ApiError && settings.error.code === 'forbidden';
  // latest forgets the outcome of the screen's other actions, so only the
  // latest action's refusal or result shows.
  const latest = (keep: Action) => {
    const actions: Action[] = [save, connect, disconnect];
    for (const action of actions) {
      if (action !== keep && (action.isError || action.isSuccess)) {
        action.reset();
      }
    }
    setLineSaved(false);
  };
  let done = '';
  if (save.isSuccess) {
    done = t('settings.saved');
  } else if (lineSaved) {
    done = t('settings.lineSaved');
  } else if (disconnect.isSuccess) {
    done = t('settings.lineDisconnected');
  }
  return (
    <AdminPage title={t('settings.title')}>
      {settings.isPending && <p className="text-muted-foreground">{t('app.loading')}</p>}
      {forbidden ? (
        <Notice>{t('settings.forbidden')}</Notice>
      ) : (
        <ErrorMessage error={settings.error} />
      )}
      {/* Empty, it takes no room; it stays in the page so what it says is read. */}
      <p
        role="status"
        className="rounded-control bg-success-soft px-4 py-3 text-success empty:sr-only"
      >
        {done}
      </p>
      {settings.data && (
        <>
          <GeneralForm
            settings={settings.data}
            save={save}
            busy={busy}
            onAct={() => {
              latest(save);
            }}
          />
          <LineSection
            settings={settings.data}
            connect={connect}
            disconnect={disconnect}
            busy={busy}
            onAct={(action) => {
              latest(action);
            }}
            onConnected={() => {
              setLineSaved(true);
            }}
            onEdit={() => {
              setLineSaved(false);
            }}
          />
        </>
      )}
    </AdminPage>
  );
}

// GeneralForm sets the trade cutoff and the default language. The cutoff
// takes focus when the screen opens.
function GeneralForm(props: {
  settings: Settings;
  save: ReturnType<typeof useSaveSettings>;
  busy: boolean;
  onAct: () => void;
}) {
  const { save } = props;
  const { t } = useTranslation();
  const [cutoff, setCutoff] = useState(String(props.settings.tradeCutoffHours));
  const [language, setLanguage] = useState<Language>(props.settings.defaultLanguage);
  const ids = { cutoff: useId(), language: useId() };
  const first = useFocusOnOpen<HTMLInputElement>();
  // forget forgets the outcome of the last save, once the form changes.
  const forget = () => {
    if (save.isError || save.isSuccess) {
      save.reset();
    }
  };
  return (
    <form
      className={cardClass}
      onSubmit={(e) => {
        e.preventDefault();
        props.onAct();
        save.mutate({ tradeCutoffHours: Number(cutoff), defaultLanguage: language });
      }}
    >
      <div className="flex flex-col gap-1">
        <label htmlFor={ids.cutoff} className={labelClass}>
          {t('settings.cutoff')}
        </label>
        <input
          id={ids.cutoff}
          ref={first}
          type="number"
          inputMode="numeric"
          min={1}
          max={720}
          step={1}
          required
          value={cutoff}
          className={`${controlClass} w-32 tabular-nums`}
          onChange={(e) => {
            setCutoff(e.target.value);
            forget();
          }}
        />
      </div>
      <div className="flex flex-col gap-1">
        <label htmlFor={ids.language} className={labelClass}>
          {t('settings.language')}
        </label>
        <select
          id={ids.language}
          value={language}
          className={controlClass}
          onChange={(e) => {
            setLanguage(e.target.value === 'en' ? 'en' : 'th');
            forget();
          }}
        >
          {languages.map((lng) => (
            <option key={lng} value={lng}>
              {t(`language.${lng}`)}
            </option>
          ))}
        </select>
      </div>
      <ErrorMessage error={save.error} />
      <Button type="submit" disabled={props.busy} className="self-start">
        {t('settings.save')}
      </Button>
    </form>
  );
}

const noChannel = { loginChannelId: '', loginChannelSecret: '', messagingAccessToken: '' };

// LineSection connects the LINE Official Account, or, once one is
// connected, shows only its channel ID and since when, and changes or
// disconnects it. What is typed is sent trimmed, as a paste often brings a
// space or a line break along. The secret and token stay in the form only
// until the API takes them: on success the form is emptied and the
// mutation reset at once. Before the admin sends a channel the section says
// whether it keeps the staff's LINE links (the channel in use) or clears
// them (any other).
function LineSection(props: {
  settings: Settings;
  connect: ReturnType<typeof useConnectLine>;
  disconnect: ReturnType<typeof useDisconnectLine>;
  busy: boolean;
  onAct: (action: Action) => void;
  onConnected: () => void;
  onEdit: () => void;
}) {
  const { connect, disconnect } = props;
  const { line } = props.settings;
  const { t, i18n } = useTranslation();
  const [form, setForm] = useState(noChannel);
  const [confirming, setConfirming] = useState(false);
  // focusTo is where focus goes once the disconnect question is answered.
  const [focusTo, setFocusTo] = useState<'button' | 'heading' | null>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const disconnectButton = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (focusTo === 'button') {
      disconnectButton.current?.focus();
    } else if (focusTo === 'heading') {
      heading.current?.focus();
    }
  }, [focusTo]);
  const set = (change: Partial<typeof form>) => {
    setForm((f) => ({ ...f, ...change }));
    if (connect.isError || connect.isSuccess) {
      connect.reset();
    }
    props.onEdit();
  };
  const channelId = form.loginChannelId.trim();
  const keepsLinks = line.connected && channelId !== '' && channelId === line.loginChannelId;
  const since = line.connectedAt
    ? new Date(line.connectedAt).toLocaleDateString(i18n.language, {
        day: 'numeric',
        month: 'long',
        year: 'numeric',
      })
    : '';
  return (
    <section className={cardClass}>
      <h2 ref={heading} tabIndex={-1} className={cardTitleClass}>
        {t('settings.line')}
      </h2>
      {line.connected && (
        <>
          <p>
            {since
              ? t('settings.lineConnected', { id: line.loginChannelId ?? '', at: since })
              : t('settings.lineConnectedNoDate', { id: line.loginChannelId ?? '' })}
          </p>
          {confirming ? (
            <DisconnectConfirm
              onAnswer={(yes) => {
                setConfirming(false);
                setFocusTo(yes ? 'heading' : 'button');
                if (yes) {
                  props.onAct(disconnect);
                  disconnect.mutate();
                }
              }}
            />
          ) : (
            <button
              ref={disconnectButton}
              type="button"
              disabled={props.busy}
              className={buttonClass('outline', 'self-start')}
              onClick={() => {
                setFocusTo(null);
                setConfirming(true);
              }}
            >
              {t('settings.lineDisconnect')}
            </button>
          )}
          <ErrorMessage error={disconnect.error} />
        </>
      )}
      <form
        className={`flex flex-col gap-3 ${line.connected ? 'border-t border-border pt-4' : ''}`.trim()}
        onSubmit={(e) => {
          e.preventDefault();
          props.onAct(connect);
          connect.mutate(
            {
              loginChannelId: channelId,
              loginChannelSecret: form.loginChannelSecret.trim(),
              messagingAccessToken: form.messagingAccessToken.trim(),
            },
            {
              onSuccess: () => {
                setForm(noChannel);
                props.onConnected();
                connect.reset();
              },
            },
          );
        }}
      >
        {line.connected && <h3 className="font-semibold">{t('settings.lineChange')}</h3>}
        <p className="text-sm text-muted-foreground">{t('settings.lineHint')}</p>
        <Field
          label={t('settings.lineChannelId')}
          hint={t('settings.lineChannelIdHint')}
          value={form.loginChannelId}
          onChange={(loginChannelId) => {
            set({ loginChannelId });
          }}
          autoComplete="off"
        />
        <Field
          label={t('settings.lineSecret')}
          hint={t('settings.lineSecretHint')}
          type="password"
          value={form.loginChannelSecret}
          onChange={(loginChannelSecret) => {
            set({ loginChannelSecret });
          }}
          autoComplete="new-password"
        />
        <Field
          label={t('settings.lineToken')}
          type="password"
          value={form.messagingAccessToken}
          onChange={(messagingAccessToken) => {
            set({ messagingAccessToken });
          }}
          autoComplete="new-password"
        />
        <Notice tone={keepsLinks ? 'info' : 'warning'}>
          {keepsLinks ? t('settings.lineLinksKept') : t('settings.lineLinksCleared')}
        </Notice>
        <ErrorMessage error={connect.error} />
        <Button type="submit" disabled={props.busy} className="self-start">
          {line.connected ? t('settings.lineChangeSubmit') : t('settings.lineConnect')}
        </Button>
      </form>
    </section>
  );
}

// DisconnectConfirm asks whether to disconnect LINE, saying that it may
// clear every staff member's LINE link. It takes focus when it appears.
function DisconnectConfirm(props: { onAnswer: (yes: boolean) => void }) {
  const { t } = useTranslation();
  const question = useFocusOnOpen<HTMLParagraphElement>();
  return (
    <div className="flex flex-col gap-2">
      <p ref={question} tabIndex={-1}>
        {t('settings.lineDisconnectConfirm')}
      </p>
      <div className="flex flex-wrap gap-2">
        <Button
          variant="danger"
          onClick={() => {
            props.onAnswer(true);
          }}
        >
          {t('settings.lineDisconnectYes')}
        </Button>
        <Button
          variant="outline"
          onClick={() => {
            props.onAnswer(false);
          }}
        >
          {t('settings.lineDisconnectNo')}
        </Button>
      </div>
    </div>
  );
}
