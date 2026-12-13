import { describe, expect, it } from 'vitest';
import { goPath } from '../web/backend';

// Every path the web app calls has a Go route (backend/internal/modules/crm/module.go and the app modules).
describe('goPath', () => {
  it.each([
    ['/api/me', '/admin/v1/crm/me'],
    ['/api/records?team=d2mn&stage=C9%3AWON', '/admin/v1/crm/records?team=d2mn&stage=C9%3AWON'],
    ['/api/record/2/101/stage', '/admin/v1/crm/record/2/101/stage'],
    ['/api/record/2/101/documents/abc/file', '/admin/v1/crm/record/2/101/documents/abc/file'],
    ['/api/flow/deal/5/fee-paid', '/admin/v1/crm/flow/deal/5/fee-paid'],
    ['/api/admin/view-as', '/admin/v1/crm/admin/view-as'],
    ['/api/admin/staff', '/admin/v1/staff'],
    ['/api/admin/staff/6b0f9f0e-1d2c-4b8e-9a51-1c2d3e4f5a6b', '/admin/v1/staff/6b0f9f0e-1d2c-4b8e-9a51-1c2d3e4f5a6b'],
    ['/api/finance/payroll/kr/2026-11/calculate', '/admin/v1/finance/payroll/kr/2026-11/calculate'],
    ['/api/finance/budget?mine=1', '/admin/v1/finance/budget?mine=1'],
    ['/api/test/records', '/admin/v1/crm/test/records'],
    ['/api/bitrix/disconnect', '/admin/v1/crm/bitrix/disconnect'],
    ['/api/app/access', '/admin/v1/crm/app/access'],
    ['/api/app/status', '/admin/v1/crm/app/status'],
    ['/api/app/record/2/101/messages', '/admin/v1/crm/app/record/2/101/messages'],
    ['/api/app/posts?status=draft', '/admin/v1/posts?status=draft'],
    ['/api/app/posts/7/publish', '/admin/v1/posts/7/publish'],
    ['/api/app/students?q=bat', '/admin/v1/students?q=bat'],
    ['/api/app/students/9/relink', '/admin/v1/students/9/relink'],
    ['/api/app/students/9', '/admin/v1/students/9'],
    ['/api/app/conversations/3/messages', '/admin/v1/chat/conversations/3/messages'],
    ['/api/app/groups/kr', '/admin/v1/groups/kr'],
    ['/api/app/training/courses', '/admin/v1/training/courses'],
    ['/api/app/training/courses/abc/steps', '/admin/v1/training/courses/abc/steps'],
    ['/api/app/training/classes?status=open', '/admin/v1/training/classes?status=open'],
    ['/api/app/training/classes/xyz/sessions/generate', '/admin/v1/training/classes/xyz/sessions/generate'],
    ['/api/app/training/students?courseId=abc', '/admin/v1/training/students?courseId=abc'],
    ['/api/app/training/courses/4', '/admin/v1/training/courses/4'],
    ['/api/app/training/schedule-types', '/admin/v1/training/schedule-types'],
    ['/api/app/training/teachers', '/admin/v1/training/teachers'],
    ['/api/app/training/assessments?status=open', '/admin/v1/training/assessments?status=open'],
    ['/api/app/training/classes/4/attendance?date=2026-12-09', '/admin/v1/training/classes/4/attendance?date=2026-12-09'],
    ['/v1/schools?q=x', '/v1/schools?q=x'],
  ])('%s → %s', (from, to) => expect(goPath(from)).toBe(to));
});
