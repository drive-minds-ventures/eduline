import { expect, it } from 'vitest';
import { requirementPages } from '../../student/src/features/schoolChoices/requirementPages';

it('orders active schools, showing each level once and excluding declined choices', () => {
  expect(requirementPages([
    { pageId: 'g-korea', rank: 3, status: 'approved' },
    { pageId: 'u-korea', rank: 1, status: 'pending' },
    { pageId: 'u-other', rank: 2, status: 'declined' },
    { pageId: 'u-korea', rank: 4, status: 'pending' },
  ])).toEqual(['u-korea', 'g-korea']);
});

it('does not invent a selected school for empty or declined lists', () => {
  expect(requirementPages([])).toEqual([]);
  expect(requirementPages([{ pageId: 'u-other', rank: 1, status: 'declined' }])).toEqual([]);
});
