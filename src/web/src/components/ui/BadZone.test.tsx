import { act, render } from '@testing-library/react';
import { setLanguage } from '@/lib/i18n';
import { BadZone } from './BadZone';

describe('a time zone the browser cannot read', () => {
  it('is said in place of what needs it, as the field error alert, in Thai and English', () => {
    const { container } = render(<BadZone zone="Mars/Olympus" />);
    expect(container.innerHTML).toBe(
      '<p role="alert" class="font-medium text-danger">' +
        'อ่านเขตเวลาของโรงพยาบาล (Mars/Olympus) ไม่ได้ จึงแสดงตารางเวรไม่ได้</p>',
    );
    act(() => {
      setLanguage('en');
    });
    expect(container).toHaveTextContent(
      'The hospital’s time zone, Mars/Olympus, cannot be read, so its roster cannot be shown.',
    );
  });
});
