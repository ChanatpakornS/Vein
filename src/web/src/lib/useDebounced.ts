import { useEffect, useState } from 'react';

// useDebounced is value once it has stayed the same for ms milliseconds,
// such as a search typed into a field, so that the server is asked once
// the typing stops rather than at every key.
export function useDebounced<T>(value: T, ms: number): T {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const id = setTimeout(() => {
      setSettled(value);
    }, ms);
    return () => {
      clearTimeout(id);
    };
  }, [value, ms]);
  return settled;
}
