'use client';

import { useFocusOnOpen } from '@/lib/useFocusOnOpen';
import { Button, type ButtonSize } from './Button';

// Confirm asks question before a change that is hard to undo: yes, a danger
// button, makes it; no, an outline one, does not; onAnswer hears which. It
// takes focus when it appears, so a person who asked for the change, by
// keyboard or with a screen reader, lands on the question. busy holds yes
// while a change is in flight; size is both buttons' size.
export function Confirm(props: {
  question: string;
  yes: string;
  no: string;
  onAnswer: (yes: boolean) => void;
  busy?: boolean;
  size?: ButtonSize;
}) {
  const question = useFocusOnOpen<HTMLParagraphElement>();
  const size = props.size ?? 'normal';
  return (
    <div className="flex flex-col gap-2">
      <p ref={question} tabIndex={-1}>
        {props.question}
      </p>
      <div className="flex flex-wrap gap-2">
        <Button
          variant="danger"
          size={size}
          disabled={props.busy ?? false}
          onClick={() => {
            props.onAnswer(true);
          }}
        >
          {props.yes}
        </Button>
        <Button
          variant="outline"
          size={size}
          onClick={() => {
            props.onAnswer(false);
          }}
        >
          {props.no}
        </Button>
      </div>
    </div>
  );
}
