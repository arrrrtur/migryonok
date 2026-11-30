import { useState } from 'react';
import { t } from '../i18n/ru';

/**
 * Чип «+ Своё»: по касанию превращается в поле ввода. window.prompt в WebView Telegram
 * работает не везде, поэтому ввод прямо в строке чипов.
 */
export function AddChip({
  label, placeholder, onAdd, maxLength = 40,
}: {
  label: string;
  placeholder: string;
  onAdd: (text: string) => void;
  maxLength?: number;
}) {
  const [open, setOpen] = useState(false);
  const [text, setText] = useState('');

  if (!open) {
    return (
      <button type="button" className="chip add" onClick={() => setOpen(true)}>
        {label}
      </button>
    );
  }

  const submit = () => {
    const v = text.trim();
    if (v) onAdd(v);
    setText('');
    setOpen(false);
  };

  return (
    <form
      className="addchip"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <input
        className="field"
        autoFocus
        value={text}
        maxLength={maxLength}
        placeholder={placeholder}
        aria-label={placeholder}
        onChange={(e) => setText(e.target.value)}
        onBlur={submit}
      />
      <button type="submit" className="chip on">
        {t.common.add}
      </button>
    </form>
  );
}
