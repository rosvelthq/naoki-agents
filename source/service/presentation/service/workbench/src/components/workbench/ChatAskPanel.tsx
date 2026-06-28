import { useState } from "react";

import { WbButton } from "@/components/workbench/WbButton";
import { WbTextarea } from "@/components/workbench/FormField";
import type { AskUserQuestion } from "@/lib/chatAsk";

const CUSTOM = "__custom__";

type Props = {
  question: AskUserQuestion;
  disabled?: boolean;
  onAnswer: (text: string) => void;
};

export function ChatAskPanel({ question, disabled, onAnswer }: Props) {
  const [selected, setSelected] = useState<string | null>(null);
  const [custom, setCustom] = useState("");

  if (question.kind === "confirm") {
    return (
      <div className="wb-chat-ask" role="group" aria-label="Confirmation">
        <p className="wb-chat-ask-question">{question.question}</p>
        <div className="wb-chat-ask-actions">
          <WbButton
            type="button"
            variant="primary"
            disabled={disabled}
            onClick={() => onAnswer("Yes, go ahead.")}
          >
            Confirm
          </WbButton>
          <WbButton type="button" disabled={disabled} onClick={() => onAnswer("No, cancel that.")}>
            Cancel
          </WbButton>
        </div>
      </div>
    );
  }

  const isCustom = selected === CUSTOM;
  const canSend = !disabled && (isCustom ? custom.trim() !== "" : selected !== null);

  function submit() {
    if (isCustom) {
      const text = custom.trim();
      if (text) {
        onAnswer(text);
      }
      return;
    }
    if (selected !== null) {
      onAnswer(selected);
    }
  }

  return (
    <div className="wb-chat-ask" role="group" aria-label="Choose an option">
      <p className="wb-chat-ask-question">{question.question}</p>
      <div className="wb-chat-ask-options">
        {question.options.map((opt) => (
          <label key={opt} className="wb-chat-ask-option">
            <input
              type="radio"
              name="chat-ask"
              checked={selected === opt}
              disabled={disabled}
              onChange={() => setSelected(opt)}
            />
            <span>{opt}</span>
          </label>
        ))}
        {question.allowCustom ? (
          <label className="wb-chat-ask-option">
            <input
              type="radio"
              name="chat-ask"
              checked={isCustom}
              disabled={disabled}
              onChange={() => setSelected(CUSTOM)}
            />
            <span>Write more…</span>
          </label>
        ) : null}
      </div>

      {isCustom ? (
        <WbTextarea
          className="wb-chat-ask-custom"
          rows={2}
          value={custom}
          disabled={disabled}
          placeholder="Type your answer…"
          onChange={(e) => setCustom(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.shiftKey) {
              e.preventDefault();
              if (canSend) {
                submit();
              }
            }
          }}
        />
      ) : null}

      <div className="wb-chat-ask-actions">
        <WbButton type="button" variant="primary" disabled={!canSend} onClick={submit}>
          Send
        </WbButton>
      </div>
    </div>
  );
}
