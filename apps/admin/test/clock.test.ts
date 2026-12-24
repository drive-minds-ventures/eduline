import { describe, expect, it } from 'vitest';
import { fmtDistance, fmtMinutes, hoursDiffer, metresBetween, officeTime, parseCoords } from '../web/clock';

describe('clock', () => {
  it('reads coordinates and Google Maps links, the pin before the middle of the map', () => {
    expect(parseCoords('10.5, 20.25')).toEqual({ lat: 10.5, lng: 20.25 });
    expect(parseCoords('(10.5, -20.25)')).toEqual({ lat: 10.5, lng: -20.25 });
    expect(parseCoords('https://www.google.com/maps/place/X/@10.1,20.1,17z/data=!3m1!4b1!4m6!3m5!1s0x0!8m2!3d10.5!4d20.25!16s')).toEqual({ lat: 10.5, lng: 20.25 });
    expect(parseCoords('https://www.google.com/maps/@10.1,20.1,17z')).toEqual({ lat: 10.1, lng: 20.1 });
    expect(parseCoords('https://www.google.com/maps?q=10.5%2C20.25')).toEqual({ lat: 10.5, lng: 20.25 });
    for (const bad of ['', 'https://maps.app.goo.gl/abc123', 'Main street 5', '95, 20']) expect(parseCoords(bad), bad).toBeNull();
  });

  it('shows the office time, not the computer time', () => {
    expect(officeTime('2026-12-01T15:30:00Z', 'kr')).toBe('2026-12-02T00:30');
    expect(officeTime('2026-12-01T15:30:00Z', 'mn')).toBe('2026-12-01T23:30');
  });

  it('writes minutes and distances', () => {
    expect(fmtMinutes(485)).toBe('8:05');
    expect(fmtDistance(metresBetween({ lat: 10, lng: 20 }, { lat: 10.01, lng: 20 }), { m: 'm', km: 'km' })).toBe('1.1 km');
  });

  it('finds whose payroll hours are not what they clocked', () => {
    const h = (employeeId: string, hours: number, own = false) => ({ employeeId, hours, waiting: 0, own });
    const saved = [{ employeeId: 'a', regularHours: 150, overtimeHours: 10 }, { employeeId: 'b', regularHours: 100, overtimeHours: 0 }];
    expect(hoursDiffer([h('a', 160), h('b', 120), h('c', 8), h('me', 5, true), h('d', 0)], saved).map((x) => x.employeeId)).toEqual(['b', 'c']);
  });
});
