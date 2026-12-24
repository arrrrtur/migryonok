// Сверка типов приложения с ответами сервера. Работает только при проверке типов (tsc): если сервер
// переименовал, убрал или сделал необязательным поле, которое ждёт приложение, сборка не пройдёт.
// Схема schema.gen.ts создаётся из структур сервера: make api-types.
import type * as App from './types';
import type * as Server from './schema.gen';

/** Тип приложения без уточнений: 'nsaid' → string, 1 | 2 → number. */
type Wide<T> =
  T extends string ? string
  : T extends number ? number
  : T extends boolean ? boolean
  : T extends (infer E)[] ? Wide<E>[]
  : T extends object ? { [K in keyof T]: Wide<T[K]> }
  : T;

type DeepPartial<T> = T extends (infer E)[] ? DeepPartial<E>[] : T extends object ? { [K in keyof T]?: DeepPartial<T[K]> } : T;

/** Ответ сервера содержит всё, чего ждёт приложение. */
type Reads<S extends Wide<A>, A> = [S, A];
type Ok<T extends true> = T;

export type Responses = [
  Reads<Server.Me, App.Me>,
  Reads<Server.Medication, App.Medication>,
  Reads<Server.Trigger, App.Trigger>,
  Reads<Server.Attack, App.Attack>,
  Reads<Server.Today, Omit<App.Today, 'pressure'>>,
  Reads<Server.CalendarMonth, App.CalendarMonth>,
  Reads<Server.Insights, App.Insights>,
  Reads<Server.DoctorReport, App.DoctorReport>,
  Reads<Server.ReminderSettings, App.ReminderSettings>,
  Reads<Server.MidasState, App.MidasState>,
  Reads<Server.VisitState, App.VisitState>,
  Reads<Server.DoctorLinkState, App.DoctorLinkState>,
];

/** Поля тела запроса, которых сервер не знает. */
type Unknown<A, S> = Exclude<keyof A, keyof S>;
type Fits<A, S> = [Unknown<A, S>] extends [never] ? (Wide<A> extends DeepPartial<S> ? true : false) : false;

export type Requests = [
  Ok<Fits<App.OnboardingInput, Server.OnboardingInput>>,
  Ok<Fits<App.MedicationInput, Server.MedicationInput>>,
  Ok<Fits<App.MedReminderInput, Server.MedReminderInput>>,
  Ok<Fits<App.AttackInput, Server.AttackInput>>,
  Ok<Fits<App.AttackPatch, Server.AttackInput>>,
  Ok<Fits<App.ReadingInput, Server.ReadingInput>>,
  Ok<Fits<App.ReminderPatch, Server.ReminderPatch>>,
  Ok<Fits<App.ErrorReport, Server.ErrorReport>>,
];
