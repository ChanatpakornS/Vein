import { render } from '@testing-library/react';
import { FieldError } from './FieldError';

// Six features wrote a field's error by hand as this paragraph before they
// shared FieldError; the shared one must stay the same element, role and
// look, with the id only when one is given.
describe('a field’s error, as the screens wrote it by hand (QA)', () => {
  it('is the same alert paragraph in the danger colour, with or without an id', () => {
    const { container } = render(
      <>
        <FieldError id="reason-error">Give a reason.</FieldError>
        <FieldError>The zone cannot be read.</FieldError>
      </>,
    );
    expect(container.innerHTML).toBe(
      '<p id="reason-error" role="alert" class="font-medium text-danger">Give a reason.</p>' +
        '<p role="alert" class="font-medium text-danger">The zone cannot be read.</p>',
    );
  });
});
