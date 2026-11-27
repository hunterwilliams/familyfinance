import type { AuthUser, Member } from './api';

export function defaultPaidByKey(me: AuthUser | null, members: Member[]) {
  const linked = members.find((m) => m.id === me?.member_id) || members[0];
  if (!linked) return 'family_checking';
  if (linked.default_paid_from === 'family_checking') return 'family_checking';
  return linked.id;
}
