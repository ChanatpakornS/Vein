import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Confirm } from './Confirm';

describe('a confirm box', () => {
  it('asks its question with focus on it, hears each answer, and holds yes while busy', async () => {
    const answers: boolean[] = [];
    const ask = (busy?: boolean) => (
      <Confirm
        question="Remove the value?"
        yes="Remove it"
        no="Keep it"
        onAnswer={(yes) => {
          answers.push(yes);
        }}
        {...(busy === undefined ? {} : { busy })}
      />
    );
    const { rerender } = render(ask());
    expect(screen.getByText('Remove the value?')).toHaveFocus();
    await userEvent.click(screen.getByRole('button', { name: 'Remove it' }));
    await userEvent.click(screen.getByRole('button', { name: 'Keep it' }));
    expect(answers).toEqual([true, false]);
    rerender(ask(true));
    expect(screen.getByRole('button', { name: 'Remove it' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Keep it' })).toBeEnabled();
  });
});
