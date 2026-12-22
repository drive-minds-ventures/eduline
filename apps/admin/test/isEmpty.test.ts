import { describe, it, expect } from 'vitest';
import { isEmpty } from '../shared/portal';

describe('isEmpty', () => {
  it('reads Bitrix24 0 as empty for list, staff and link fields', () => {
    expect(isEmpty(0, 'iblock_element')).toBe(true);
    expect(isEmpty('0', 'employee')).toBe(true);
    expect(isEmpty(155, 'iblock_element')).toBe(false);
  });
  it('keeps 0 as a value for numbers', () => {
    expect(isEmpty(0, 'integer')).toBe(false);
    expect(isEmpty(0, 'double')).toBe(false);
  });
});
