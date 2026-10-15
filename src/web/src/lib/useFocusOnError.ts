import { useEffect, useRef } from 'react';

// useFocusOnError moves focus to target() each time a new error arrives, so
// a person who submits a form hears or sees at once what went wrong: the
// first field the error is about, or the message itself.
export function useFocusOnError(error: unknown, target: () => HTMLElement | null): void {
  const latest = useRef(target);
  useEffect(() => {
    latest.current = target;
  });
  useEffect(() => {
    if (error) {
      latest.current()?.focus();
    }
  }, [error]);
}
