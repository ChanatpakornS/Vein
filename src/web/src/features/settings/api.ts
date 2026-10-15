import { useMutation, useQueryClient } from '@tanstack/react-query';
import { api, unwrap, unwrapEmpty } from '@/lib/api/client';
import { keys } from '@/lib/api/queries';
import type { LineConnect, SettingsChange } from '@/lib/api/types';
import { adminKeys } from '@/lib/api/keys';
import { useChange } from '@/lib/api/mutations';

// useSaveSettings sets the trade cutoff and the default language, and
// reloads the organisation, which carries the language the app starts in. A
// read of the settings still on its way is cancelled first, so an older
// answer cannot overwrite this one. A refusal reloads the settings, which
// may be out of date.
export function useSaveSettings() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async (body: SettingsChange) => unwrap(await api.PUT('/settings', { body })),
    onSuccess: async (settings) => {
      await client.cancelQueries({ queryKey: adminKeys.settings });
      client.setQueryData(adminKeys.settings, settings);
      await client.invalidateQueries({ queryKey: keys.org });
    },
    onError: () => client.invalidateQueries({ queryKey: adminKeys.settings }),
  });
}

// useConnectLine connects the organisation's LINE Official Account, or
// replaces its channel. The secret and token it sends are its variables:
// the screen resets the mutation as soon as the API answers, and gcTime 0
// drops it from the cache at once. Like useSaveSettings, it cancels a read
// of the settings on its way. A new login channel clears the staff's LINE
// links, the admin's own among them, so the session is reloaded too, in the
// background: the outcome does not wait for it.
export function useConnectLine() {
  const client = useQueryClient();
  return useMutation({
    gcTime: 0,
    mutationFn: async (body: LineConnect) => unwrap(await api.PUT('/settings/line', { body })),
    onSuccess: async (settings) => {
      await client.cancelQueries({ queryKey: adminKeys.settings });
      client.setQueryData(adminKeys.settings, settings);
      void client.invalidateQueries({ queryKey: keys.session });
    },
    onError: () => client.invalidateQueries({ queryKey: adminKeys.settings }),
  });
}

// useDisconnectLine disconnects the organisation's LINE Official Account,
// which clears the staff's LINE links; like useConnectLine, it reloads the
// session.
export function useDisconnectLine() {
  return useChange(
    adminKeys.settings,
    async () => {
      unwrapEmpty(await api.DELETE('/settings/line'));
    },
    [keys.session],
  );
}
