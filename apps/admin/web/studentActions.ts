import type { Team } from '../shared/teams';

export function studentWorkspace(team: Team | undefined, et: number, category: number, stage: string) {
  return !!team && ['d2mn', 'd2kr', 'd4mn', 'surgalt'].includes(team.id)
    && team.scopes.some(s => s.entityTypeId === et && s.categoryId === category && (!s.stages || s.stages.includes(stage)));
}

export const studentBase = 'https://student.eduline.mn';
export const materialCards = [
  { title: 'Материал бөглөх', url: studentBase + '/documents' },
  { title: 'Форм бөглөх', url: studentBase + '/advisor-forms' },
];

export function documentChecked(value: unknown) {
  return value === true || value === 'Y' || value === '1' || value === 1;
}
