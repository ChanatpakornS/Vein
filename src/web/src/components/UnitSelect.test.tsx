import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { vi } from 'vitest';
import { units, ward } from '../test/admin';
import { UnitSelect } from './UnitSelect';

describe('AC-01 unit picker', () => {
  it('indents each unit by its depth with spaces the browser keeps', () => {
    render(<UnitSelect label="Under" units={units} value="" onChange={vi.fn()} none="None" />);
    const options = within(screen.getByLabelText('Under')).getAllByRole('option');
    expect(options.map((o) => o.textContent)).toEqual([
      'None',
      'Wattana',
      '  Medicine',
      '    Ward 5',
    ]);
  });

  it('leaves out the unit excluded and reports the unit picked', async () => {
    const onChange = vi.fn();
    render(
      <UnitSelect label="Under" units={units} value="" onChange={onChange} exclude={ward.id} />,
    );
    const select = screen.getByLabelText('Under');
    expect(within(select).queryByRole('option', { name: /Ward 5/ })).toBeNull();
    await userEvent.selectOptions(select, units[1]?.id ?? '');
    expect(onChange).toHaveBeenCalledWith(units[1]?.id);
  });
});
