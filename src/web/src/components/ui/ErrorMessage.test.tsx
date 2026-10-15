import { act, render, screen } from '@testing-library/react';
import { ApiError } from '@/lib/api/client';
import { setLanguage } from '@/lib/i18n';
import { ErrorMessage } from './ErrorMessage';

function show(code: string, params: Record<string, unknown> = {}, status = 400) {
  render(<ErrorMessage error={new ApiError(status, code, params)} />);
  return screen.getByRole('alert');
}

describe('an API refusal, in the reader’s language', () => {
  const codes = [
    {
      code: 'bad_origin',
      status: 403,
      th: 'โปรดโหลดหน้าใหม่ หรือเปิดแอปจากที่อยู่เว็บของโรงพยาบาลเอง',
      en: "Reload the page, or open the app from the hospital's own web address.",
    },
    {
      code: 'payload_too_large',
      status: 413,
      th: 'ข้อมูลที่ส่งมีขนาดใหญ่เกินไป',
      en: 'What was sent is too large.',
    },
    {
      code: 'unsupported_media_type',
      status: 415,
      th: 'ระบบอ่านข้อมูลที่ส่งมาไม่ได้',
      en: 'Vein cannot read what was sent.',
    },
  ];

  for (const c of codes) {
    it(`says ${c.code} in Thai and English, not "something went wrong"`, () => {
      expect(show(c.code, {}, c.status)).toHaveTextContent(c.th);
      act(() => {
        setLanguage('en');
      });
      expect(screen.getByRole('alert')).toHaveTextContent(c.en);
      expect(screen.getByRole('alert')).not.toHaveTextContent('Something went wrong');
    });
  }
});

describe('a lock, and when it ends', () => {
  const now = new Date('2026-10-04T12:00:00Z');
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(now);
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  const time = (iso: string, lng: string) =>
    new Date(iso).toLocaleTimeString(lng, { hour: '2-digit', minute: '2-digit' });

  it('gives only the time when the lock ends today', () => {
    const until = '2026-10-04T12:15:00Z';
    const alert = show('locked', { until }, 429);
    expect(alert).toHaveTextContent(
      `ลองผิดหลายครั้งเกินไป ลองใหม่ได้หลังเวลา ${time(until, 'th')}`,
    );
    expect(alert).not.toHaveTextContent('วันที่');
  });

  it('adds the date when the lock ends another day, in Thai and English', () => {
    const until = '2026-10-06T12:15:00Z';
    const date = (lng: string) =>
      new Date(until).toLocaleDateString(lng, { day: 'numeric', month: 'long' });
    const alert = show('locked', { until }, 429);
    expect(alert).toHaveTextContent(`ลองใหม่ได้หลังเวลา ${time(until, 'th')} วันที่ ${date('th')}`);
    act(() => {
      setLanguage('en');
    });
    expect(screen.getByRole('alert')).toHaveTextContent(
      `Try again after ${time(until, 'en')} on ${date('en')}.`,
    );
  });

  for (const until of [undefined, 'not a time', 42]) {
    it(`says to try later, without a time, when until is ${String(until)}`, () => {
      const alert = show('locked', until === undefined ? {} : { until }, 429);
      expect(alert).toHaveTextContent('ลองผิดหลายครั้งเกินไป โปรดลองใหม่ภายหลัง');
      expect(alert).not.toHaveTextContent('Invalid Date');
      expect(alert).not.toHaveTextContent('{{');
      expect(alert).not.toHaveTextContent('หลังเวลา');
    });
  }
});
