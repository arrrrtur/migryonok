// Нижняя шторка поверх экрана: затемнение, закрытие касанием фона, Escape и кнопкой «Назад» Telegram.
import { useEffect, useRef, type ReactNode } from 'react';
import { useBackButton } from '../telegram/buttons';

export function Sheet({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const box = useRef<HTMLDivElement>(null);
  useBackButton(onClose);
  useEffect(() => {
    box.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [onClose]);
  return (
    <>
      <div className="sheet-bg" aria-hidden="true" onClick={onClose} />
      <div ref={box} className="sheet" role="dialog" aria-modal="true" aria-label={title} tabIndex={-1}>
        <div className="sheet-grip" aria-hidden="true" />
        <p className="h">{title}</p>
        {children}
      </div>
    </>
  );
}
