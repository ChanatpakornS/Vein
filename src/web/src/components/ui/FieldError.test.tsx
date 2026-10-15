import { render, screen } from '@testing-library/react';
import { FieldError } from './FieldError';

describe('a field’s error', () => {
  it('says what is wrong as an alert that describes the field naming it', () => {
    render(
      <>
        <input aria-label="Reason" aria-describedby="reason-error" aria-invalid />
        <FieldError id="reason-error">Give a reason.</FieldError>
        <FieldError>The zone cannot be read.</FieldError>
      </>,
    );
    expect(screen.getAllByRole('alert').map((a) => a.textContent)).toEqual([
      'Give a reason.',
      'The zone cannot be read.',
    ]);
    expect(screen.getByLabelText('Reason')).toHaveAccessibleDescription('Give a reason.');
    expect(screen.getByText('The zone cannot be read.')).not.toHaveAttribute('id');
  });
});
