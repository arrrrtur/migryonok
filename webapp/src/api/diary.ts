// Действия дневника, которые работают без сети. Сначала запрос уходит сразу; если он не дошёл,
// действие ложится в очередь на устройстве, а экран получает его результат, как от сервера.
import { DateTime } from 'luxon';
import { newClientId } from '../lib/id';
import { buildIntake } from '../lib/localAttack';
import {
  enqueue, flushOutbox, isRetryable, mustQueue, outbox, serverId, settleOp, stamp, tempId, type CreateOp, type Send,
} from '../lib/outbox';
import { applyToAttacks, type IntakePatch, type Op, type PendingContext } from '../lib/pending';
import { ApiError, api } from './client';
import { invalidateDiary, keys, queryClient } from './hooks';
import type { Attack, AttackInput, AttackPatch, Intake, Me, Medication } from './types';

const context = (): PendingContext => ({
  tz: queryClient.getQueryData<Me>(keys.me)?.tz ?? 'UTC',
  meds: queryClient.getQueryData<Medication[]>(keys.medications) ?? [],
  ids: outbox().ids,
});

/** Уже удалено (другим устройством или прошлой попыткой) — не ошибка. */
const gone = (e: unknown) => {
  if (!(e instanceof ApiError && e.status === 404)) throw e;
};

/** Временные id приступа и его приёмов → настоящие. Приём узнаём по лекарству и времени. */
function idsOf(op: CreateOp, a: Attack): [number, number][] {
  const left = [...a.intakes];
  const intakes = (op.body.intakes ?? []).flatMap((i, n): [number, number][] => {
    const time = Date.parse(i.taken_at ?? op.at);
    const at = left.findIndex((x) => x.medication_id === i.medication_id && Math.abs(Date.parse(x.taken_at) - time) < 60_000);
    return at < 0 ? [] : [[op.intakes[n], left.splice(at, 1)[0].id]];
  });
  return [[op.id, a.id], ...intakes];
}

/** Отправка из очереди: момент действия — когда его сделали, а не когда появилась сеть. */
const send: Send = async (op, id) => {
  switch (op.kind) {
    case 'create':
      return idsOf(op, await api.createAttack(op.body));
    case 'reading':
      await api.addReading(id(op.attack), { intensity: op.intensity, at: op.at, client_id: op.key });
      return [];
    case 'intake': {
      const i = op.attack == null ? await api.addLooseIntake(op.body) : await api.addIntake(id(op.attack), op.body);
      return [[op.id, i.id]];
    }
    case 'patch': {
      const { end, ...body } = op.body;
      await api.updateAttack(id(op.attack), end ? { ...body, ended_at: op.at } : body);
      return [];
    }
    case 'delete':
      await api.deleteAttack(id(op.attack)).catch(gone);
      return [];
    case 'intake-patch':
      await api.updateIntake(id(op.intake), op.body);
      return [];
    case 'intake-delete':
      await api.deleteIntake(id(op.intake)).catch(gone);
      return [];
    case 'free':
      await api.setPainFree(op.date, op.on);
      return [];
    case 'cycle':
      await api.setCycleStart(op.date, op.on);
      return [];
  }
};

export const flushDiary = () =>
  flushOutbox(send, async () => {
    await invalidateDiary();
    return queryClient.getQueryState(keys.today)?.status !== 'error';
  });

/** Сразу на сервер, а если не дошло или перед действием ждут другие — в очередь. */
async function run<T>(op: Op, direct: () => Promise<T>, local: () => T): Promise<T> {
  if (!mustQueue(op)) {
    try {
      return await direct();
    } catch (e) {
      if (!isRetryable(e)) throw e;
    }
    enqueue(op);
    return local();
  }
  enqueue(op);
  const result = local();
  void flushDiary();
  return result;
}

const base = () => ({ key: newClientId(), at: stamp() });
const after = (a: Attack, op: Op) => applyToAttacks([a], [op], context()).get(serverId(a.id)) ?? a;
/** Приступ с настоящим id, если он уже известен: экран мог остаться открытым с временным. */
const current = (a: Attack) => ({ ...a, id: serverId(a.id) });

export const diary = {
  createAttack(body: AttackInput & { client_id: string }): Promise<Attack> {
    const at = stamp();
    const op: CreateOp = {
      kind: 'create', key: body.client_id, at, id: tempId(), intakes: (body.intakes ?? []).map(tempId),
      // Без явного начала сервер взял бы время отправки.
      body: { ...body, started_at: body.started_at ?? at },
    };
    return run(op, () => api.createAttack(body), () => applyToAttacks([], [op], context()).get(op.id)!);
  },

  /** Запись, которую сервер отклонил, исправлена. */
  async fixRecord(old: CreateOp, body: AttackInput): Promise<Attack> {
    const op: CreateOp = {
      ...old, body: { ...body, client_id: old.key }, intakes: (body.intakes ?? []).map(tempId), rejected: undefined,
    };
    try {
      const a = await api.createAttack(op.body);
      settleOp(op.key, idsOf(op, a));
      void flushDiary(); // замеры и приёмы, которые её ждали
      return a;
    } catch (e) {
      if (!isRetryable(e)) throw e;
      enqueue(op);
      return applyToAttacks([], [op], context()).get(op.id)!;
    }
  },

  updateAttack(a: Attack, body: AttackPatch): Promise<Attack> {
    const op: Op = { ...base(), kind: 'patch', attack: a.id, body };
    return run(op, () => api.updateAttack(serverId(a.id), body), () => after(current(a), op));
  },

  deleteAttack(id: number): Promise<void> {
    return run({ ...base(), kind: 'delete', attack: id }, () => api.deleteAttack(serverId(id)).catch(gone), () => {});
  },

  addReading(a: Attack, intensity: number): Promise<Attack> {
    const op: Op = { ...base(), kind: 'reading', attack: a.id, intensity };
    return run(op, () => api.addReading(serverId(a.id), { intensity, client_id: op.key }), () => after(current(a), op));
  },

  /** Приём; attackId null — без приступа. */
  addIntake(attackId: number | null, body: Intake['medication_id'] | (AttackInput['intakes'] & object)[number]): Promise<Intake> {
    const b = base();
    const input = typeof body === 'number' ? { medication_id: body } : body;
    const key = input.client_id ?? b.key;
    const op: Op = {
      kind: 'intake', key, at: b.at, id: tempId(), attack: attackId,
      body: { ...input, client_id: key, taken_at: input.taken_at ?? b.at },
    };
    const direct = { ...input, client_id: key };
    return run(
      op,
      () => (attackId == null ? api.addLooseIntake(direct) : api.addIntake(serverId(attackId), direct)),
      () => buildIntake(op.body, {
        id: op.id, attackId, med: context().meds.find((m) => m.id === input.medication_id), at: DateTime.fromISO(op.at),
      }),
    );
  },

  updateIntake(id: number, body: IntakePatch): Promise<unknown> {
    return run<unknown>({ ...base(), kind: 'intake-patch', intake: id, body }, () => api.updateIntake(serverId(id), body), () => {});
  },

  deleteIntake(id: number): Promise<void> {
    return run({ ...base(), kind: 'intake-delete', intake: id }, () => api.deleteIntake(serverId(id)).catch(gone), () => {});
  },

  setPainFree(date: string, on: boolean): Promise<void> {
    return run({ ...base(), kind: 'free', date, on }, () => api.setPainFree(date, on), () => {});
  },

  setCycleStart(date: string, on: boolean): Promise<void> {
    return run({ ...base(), kind: 'cycle', date, on }, () => api.setCycleStart(date, on), () => {});
  },
};
