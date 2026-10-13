import { afterEach, beforeEach } from 'vitest';

// browserZone runs each test of the enclosing describe with the browser in
// timeZone, such as America/New_York, a zone no organisation of the tests
// uses, so a time shown in the browser's zone instead of the organisation's
// fails the test (AC-57).
export function browserZone(timeZone: string): void {
  let before: string | undefined;
  beforeEach(() => {
    before = process.env.TZ;
    process.env.TZ = timeZone;
  });
  afterEach(() => {
    if (before === undefined) {
      delete process.env.TZ;
    } else {
      process.env.TZ = before;
    }
  });
}
