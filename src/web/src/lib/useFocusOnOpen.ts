import { useEffect, useRef } from 'react';

// useFocusOnOpen returns a ref that takes focus once, when the element it
// is on first appears and open is true, so a person who opens a form, by
// keyboard or with a screen reader, lands on it. The element needs
// tabIndex -1 unless it can take focus already.
export function useFocusOnOpen<T extends HTMLElement>(open = true) {
  const ref = useRef<T>(null);
  const openAtFirst = useRef(open);
  useEffect(() => {
    if (openAtFirst.current) {
      ref.current?.focus();
    }
  }, []);
  return ref;
}
