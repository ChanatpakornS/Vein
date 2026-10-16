import { act, screen, waitFor, within } from '@testing-library/react';
import { setLanguage } from '@/lib/i18n';
import { morning, nursing, units, ward } from '@/test/admin';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { night } from '@/test/roster';
import { serve, session } from '@/test/session';
import { annMorning } from '@/test/veins';
import { VeinListScreen } from './VeinListScreen';

// The alert a day's shifts in a zone the browser cannot read leave in the
// vein list's panel, as the field error paragraph, in Thai and in English.
const thai =
  '<p role="alert" class="font-medium text-danger">' +
  'อ่านเขตเวลาของโรงพยาบาล (Mars/Olympus) ไม่ได้ จึงแสดงตารางเวรไม่ได้</p>';
const english =
  '<p role="alert" class="font-medium text-danger">' +
  'The hospital’s time zone, Mars/Olympus, cannot be read, so its roster cannot be shown.</p>';

// open serves the vein list at a hospital whose own zone the browser
// reads, with each tab's shifts in one it cannot.
function open() {
  serve({
    'GET /api/v1/session': () => json(session({ units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/my-shifts': () => json({ timeZone: 'Mars/Olympus', shifts: [annMorning] }),
    'GET /api/v1/unit-shifts': () => json({ timeZone: 'Mars/Olympus', shifts: [annMorning] }),
    'GET /api/v1/open-shifts': () => json({ timeZone: 'Mars/Olympus', shifts: [] }),
  });
}

describe('a day’s shifts in a time zone the browser cannot read (QA)', () => {
  for (const [tab, query] of [
    ['Mine', ''],
    ['My unit’s roster', '&tab=unit'],
    ['Open for me', '&tab=open'],
  ] as const) {
    it(`are said in the ${tab} tab as the field error alert, in Thai and English`, async () => {
      open();
      renderAt(<VeinListScreen />, `/shifts?date=${annMorning.date}${query}`);
      const panel = await screen.findByRole('tabpanel');
      expect((await within(panel).findByRole('alert')).outerHTML).toBe(thai);
      expect(within(panel).getAllByRole('alert')).toHaveLength(1);
      expect(within(panel).queryByRole('list')).not.toBeInTheDocument();
      act(() => {
        setLanguage('en');
      });
      await waitFor(() => {
        expect(within(panel).getByRole('alert').outerHTML).toBe(english);
      });
    });
  }
});
