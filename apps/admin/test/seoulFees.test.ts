// The Seoul fee: the same cases the server's contract is tested with (backend crm/seoul_fee.go).
import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { FEE_RULES, seoulFees, toContract, type ContractPrice, type FeeRules } from '../shared/sheetMoney';

const file = JSON.parse(readFileSync(new URL('../../../backend/internal/modules/crm/testdata/seoul_fees.json', import.meta.url), 'utf8')) as {
  rules: FeeRules; prices: ContractPrice[]; cases: { name: string; program: string; schools: string[]; others?: string[]; discount?: string; rules?: FeeRules; want: (number | null)[] }[];
};

describe('the Seoul fee', () => {
  it('has the defaults of the settings', () => expect(FEE_RULES).toEqual(file.rules));
  it.each(file.cases.map((c) => [c.name, c] as const))('%s', (_, c) => {
    expect(seoulFees(c.schools, c.program, c.others || [], file.prices, c.rules || file.rules, Number(c.discount) || 0)).toEqual(c.want);
  });
  it('keeps the amount of a contract that is made', () => {
    expect(toContract([300000, null, 0, 150000, null], 450000)).toEqual([300000, null, 0, 150000, null]);
    expect(toContract([100000, 100000, null, null, null], 150000)).toEqual([100000, 50000, null, null, null]);
    expect(toContract([0, 50000, null, null, null], 0)).toEqual([0, 0, null, null, null]);
    expect(toContract([null, 100000, null, null, null], 300000)).toEqual([null, 300000, null, null, null]);
    expect(toContract([null, null, null, null, null], 300000)).toEqual([300000, null, null, null, null]);
  });
});
