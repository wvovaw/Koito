import { Save } from "lucide-react";
import { useId, useState, type FormEvent } from "react";

import { isValidMbid } from "../model/unresolved";

interface Props {
  artistName: string;
  initialValue: string;
  saving: boolean;
  serverError: string | null;
  onSave: (mbid: string) => void;
}

export function MbidForm({ artistName, initialValue, saving, serverError, onSave }: Props) {
  const [value, setValue] = useState(initialValue);
  const [validationError, setValidationError] = useState("");
  const errorId = useId();
  const error = validationError || serverError;

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const trimmed = value.trim();
    if (!trimmed) {
      setValidationError("Enter a MusicBrainz ID");
      return;
    }
    if (!isValidMbid(trimmed)) {
      setValidationError("Enter a valid MusicBrainz ID (UUID)");
      return;
    }
    setValidationError("");
    onSave(trimmed);
  };

  return (
    <form onSubmit={handleSubmit} className="w-full">
      <div className="flex flex-col gap-2 sm:flex-row">
        <input
          type="text"
          value={value}
          onChange={(event) => {
            setValue(event.target.value);
            setValidationError("");
          }}
          aria-label={`MusicBrainz ID for ${artistName}`}
          aria-invalid={Boolean(error)}
          aria-describedby={error ? errorId : undefined}
          placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
          spellCheck={false}
          disabled={saving}
          className="h-8 min-w-0 flex-1 rounded-md border border-border bg-bg px-2.5 font-mono text-xs text-fg placeholder:text-fg-tertiary disabled:opacity-60"
        />
        <button
          type="submit"
          disabled={saving}
          className="inline-flex h-8 shrink-0 items-center justify-center gap-1 rounded-md bg-primary px-2.5 text-xs font-medium text-bg transition-colors hover:bg-primary-dim disabled:opacity-50"
        >
          <Save size={13} />
          {saving ? "Saving…" : "Save MBID"}
        </button>
      </div>
      {error && (
        <p id={errorId} role="alert" className="mt-1 text-[11px] text-error">
          {error}
        </p>
      )}
    </form>
  );
}
