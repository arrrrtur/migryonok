// Форма, из которой ушли в «Добавить лекарство»: после возврата открывается та же.
import type { FormState } from './recordForm';

export interface Parked {
  attackId: number | null;
  clientId: string;
  form: FormState;
}

let parked: Parked | null = null;

export const parkForm = (p: Parked | null) => {
  parked = p;
};
export const parkedForm = (attackId: number | null) => (parked?.attackId === attackId ? parked : null);
