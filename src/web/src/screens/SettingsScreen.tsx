'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  useConnectLine,
  useDisconnectLine,
  useSaveSettings,
  useSettings,
  type Settings,
} from '../api/admin';
import { ApiError } from '../api/client';
import { AdminPage } from '../components/AdminPage';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';
import { useFocusOnOpen } from '../components/useFocusOnOpen';
import { languages, type Language } from '../i18n';

// An Action is a change the screen makes, as far as showing only the latest
// one's refusal or result needs it.
type Action = { isError: boolean; isSuccess: boolean; reset: () => void };

// SettingsScreen sets the trade cutoff in hours (24 by default) and the
// default language (Thai by default), and connects, changes or disconnects
// the organisation's LINE Official Account (AC-08). LINE's secret and token
// are sent once and never shown again. A new channel, or none, clears the
// staff's LINE links, and the screen says so before the admin goes ahead.
// Only an Org Admin of the root may read or change settings; anyone else is
// told so instead of shown a form.
export function SettingsScreen() {
  const { t } = useTranslation();
  const settings = useSettings();
  const save = useSaveSettings();
  const connect = useConnectLine();
  const disconnect = useDisconnectLine();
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
  };
  let done = '';
  if (save.isSuccess) {
    done = t('settings.saved');
  } else if (connect.isSuccess) {
    done = t('settings.lineSaved');
  } else if (disconnect.isSuccess) {
    done = t('settings.lineDisconnected');
  }
  return (
    <AdminPage title={t('settings.title')}>
      {settings.isPending && <p>{t('app.loading')}</p>}
      {forbidden ? <p>{t('settings.forbidden')}</p> : <ErrorMessage error={settings.error} />}
      <p role="status" className="text-green-800">
        {done}
      </p>
      {settings.data && (
        <>
          <GeneralForm
            settings={settings.data}
            save={save}
            onAct={() => {
              latest(save);
            }}
          />
          <LineSection
            settings={settings.data}
            connect={connect}
            disconnect={disconnect}
            onAct={(action) => {
              latest(action);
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
      className="flex flex-col gap-3 rounded border border-slate-300 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        props.onAct();
        save.mutate({ tradeCutoffHours: Number(cutoff), defaultLanguage: language });
      }}
    >
      <label htmlFor={ids.cutoff} className="font-medium">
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
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          setCutoff(e.target.value);
          forget();
        }}
      />
      <label htmlFor={ids.language} className="font-medium">
        {t('settings.language')}
      </label>
      <select
        id={ids.language}
        value={language}
        className="rounded border border-slate-400 px-3 py-2"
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
      <ErrorMessage error={save.error} />
      <button
        type="submit"
        disabled={save.isPending}
        className="self-start rounded bg-slate-800 px-4 py-2 text-white disabled:opacity-50"
      >
        {t('settings.save')}
      </button>
    </form>
  );
}

const noChannel = { loginChannelId: '', loginChannelSecret: '', messagingAccessToken: '' };

// LineSection connects the LINE Official Account, or, once one is
// connected, shows only its channel ID and since when, and changes or
// disconnects it. The secret and token stay in the form only until the API
// takes them.
function LineSection(props: {
  settings: Settings;
  connect: ReturnType<typeof useConnectLine>;
  disconnect: ReturnType<typeof useDisconnectLine>;
  onAct: (action: Action) => void;
}) {
  const { connect, disconnect } = props;
  const { line } = props.settings;
  const { t, i18n } = useTranslation();
  const [form, setForm] = useState(noChannel);
  const [confirming, setConfirming] = useState(false);
  const set = (change: Partial<typeof form>) => {
    setForm((f) => ({ ...f, ...change }));
    if (connect.isError || connect.isSuccess) {
      connect.reset();
    }
  };
  const since = line.connectedAt
    ? new Date(line.connectedAt).toLocaleDateString(i18n.language, {
        day: 'numeric',
        month: 'long',
        year: 'numeric',
      })
    : '';
  return (
    <section className="flex flex-col gap-3 rounded border border-slate-300 p-3">
      <h2 className="font-semibold">{t('settings.line')}</h2>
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
                if (yes) {
                  props.onAct(disconnect);
                  disconnect.mutate();
                }
              }}
            />
          ) : (
            <button
              type="button"
              disabled={disconnect.isPending}
              className="self-start rounded border border-slate-400 px-4 py-2 disabled:opacity-50"
              onClick={() => {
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
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          props.onAct(connect);
          connect.mutate(form, {
            onSuccess: () => {
              setForm(noChannel);
            },
          });
        }}
      >
        {line.connected && <h3 className="font-medium">{t('settings.lineChange')}</h3>}
        <p className="text-sm text-slate-600">{t('settings.lineHint')}</p>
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
          autoComplete="off"
        />
        <Field
          label={t('settings.lineToken')}
          type="password"
          value={form.messagingAccessToken}
          onChange={(messagingAccessToken) => {
            set({ messagingAccessToken });
          }}
          autoComplete="off"
        />
        <p className="text-sm">{t('settings.lineLinksCleared')}</p>
        <ErrorMessage error={connect.error} />
        <button
          type="submit"
          disabled={connect.isPending}
          className="self-start rounded bg-green-700 px-4 py-2 text-white disabled:opacity-50"
        >
          {line.connected ? t('settings.lineChangeSubmit') : t('settings.lineConnect')}
        </button>
      </form>
    </section>
  );
}

// DisconnectConfirm asks whether to disconnect LINE, saying that it clears
// every staff member's LINE link. It takes focus when it appears.
function DisconnectConfirm(props: { onAnswer: (yes: boolean) => void }) {
  const { t } = useTranslation();
  const question = useFocusOnOpen<HTMLParagraphElement>();
  return (
    <div className="flex flex-col gap-2">
      <p ref={question} tabIndex={-1}>
        {t('settings.lineDisconnectConfirm')}
      </p>
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="rounded border border-red-700 px-3 py-1 text-red-700"
          onClick={() => {
            props.onAnswer(true);
          }}
        >
          {t('settings.lineDisconnectYes')}
        </button>
        <button
          type="button"
          className="rounded border border-slate-400 px-3 py-1"
          onClick={() => {
            props.onAnswer(false);
          }}
        >
          {t('settings.lineDisconnectNo')}
        </button>
      </div>
    </div>
  );
}
