import type { Listing, Report, Trade, TradeRequest } from '@/lib/api/types';
import { ann } from './roster';
import { annMorning } from './veins';

// The trading screens' fixture: Ann's morning shift of the listing views'
// fixture, offered for trade, and Cat, who asks for it. Plain data.
export const cat = { id: '00000000-0000-4000-8000-000000000032', name: 'Cat' };

// pass is a report whose every check passes.
export const pass: Report = {
  outcome: 'pass',
  results: [{ rule: 'eligibility', side: 'taker', severity: 'block', passed: true }],
};

// blocked is a report whose continuous duty fails at Block: 20 hours of 12.
export const blocked: Report = {
  outcome: 'block',
  results: [
    { rule: 'eligibility', side: 'taker', severity: 'block', passed: true },
    {
      rule: 'duty',
      side: 'taker',
      severity: 'block',
      passed: false,
      measure: 'minutes',
      limit: '720',
      actual: '1200',
    },
  ],
};

// overridable is a report whose rest fails at Override: 8 hours of 11.
export const overridable: Report = {
  outcome: 'override',
  results: [
    {
      rule: 'rest',
      side: 'taker',
      severity: 'override',
      passed: false,
      measure: 'minutes',
      limit: '660',
      actual: '480',
    },
  ],
};

export const listing: Listing = {
  id: '00000000-0000-4000-8000-000000000071',
  shiftId: annMorning.id,
  kind: 'release',
  state: 'open',
  listedBy: ann.id,
  createdAt: '2026-10-21T09:00:00+07:00',
};

// catsAsk is Cat's request of the listing, as she sees it.
export const catsAsk: TradeRequest = {
  id: '00000000-0000-4000-8000-000000000081',
  listingId: listing.id,
  requester: cat,
  state: 'active',
  createdAt: '2026-10-21T10:00:00+07:00',
};

// catsRequest is Cat's request with her results, as the holder sees it.
export const catsRequest: TradeRequest = { ...catsAsk, report: pass };

// trade is the trade panel of Ann's morning, changed by overrides.
export function trade(overrides: Partial<Trade> = {}): Trade {
  return {
    shiftId: annMorning.id,
    cutoffAt: '2026-11-01T08:00:00+07:00',
    toggles: { reasonRequired: false, onTop: true },
    canRelease: false,
    canRequest: false,
    requests: [],
    ...overrides,
  };
}

// tradePath is the API path of shift id's trade panel.
export function tradePath(id = annMorning.id): string {
  return `/api/v1/shifts/${id}/trade`;
}
