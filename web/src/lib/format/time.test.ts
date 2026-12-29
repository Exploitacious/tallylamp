import { describe, expect, it } from 'vitest';
import {
  ago,
  around,
  clockRange,
  clockTime,
  dayName,
  daysBetween,
  left,
  place,
  span,
  through,
  when,
  dateOf,
  midway,
} from './time';

const at = (s: string) => Math.floor(new Date(s).getTime() / 1000);
const now = at('2026-12-22T20:10:00');

describe('times in words', () => {
  it('says the half of the day once when both ends share it', () => {
    expect(clockRange(at('2026-12-22T20:00:00'), at('2026-12-22T21:30:00'))).toBe('8:00 to 9:30 PM');
    expect(clockRange(at('2026-12-22T11:00:00'), at('2026-12-22T12:30:00'))).toBe('11:00 AM to 12:30 PM');
    expect(clockRange(at('2026-12-22T20:00:00'), at('2026-12-23T00:05:00'), true)).toBe('20:00 to 00:05');
  });
  it('writes midnight and noon the way a guide does', () => {
    expect(clockTime(at('2026-12-22T00:00:00'))).toBe('12:00 AM');
    expect(clockTime(at('2026-12-22T00:00:00'), true)).toBe('00:00');
  });
  it('counts days by the calendar, not by 24 hours', () => {
    expect(daysBetween(at('2026-12-22T23:59:00'), at('2026-12-23T00:01:00'))).toBe(1);
    expect(dayName(at('2026-12-23T00:01:00'), now)).toBe('Tomorrow');
    expect(dayName(at('2026-12-25T09:00:00'), now)).toBe('Friday');
    expect(dayName(at('2026-12-29T09:00:00'), now)).toBe('Tue Dec 29');
    expect(when(at('2026-12-23T19:30:00'), now)).toBe('Tomorrow 7:30 PM');
  });
  it('keeps the day right across the hour that is skipped in spring', () => {
    expect(daysBetween(at('2027-03-13T12:00:00'), at('2027-03-14T12:00:00'))).toBe(1);
  });
  it('speaks about what is near', () => {
    expect(around(now + 42 * 60, now)).toBe('in 42 minutes');
    expect(around(now + 20, now)).toBe('Starting now');
    expect(around(now - 25 * 60, now)).toBe('Started 25 minutes ago');
    expect(around(now + 4 * 3600, now)).toBe('Tomorrow 12:10 AM');
    expect(ago(now - 7200, now)).toBe('2 hours ago');
    expect(ago(now - 90, now)).toBe('2 minutes ago');
  });
  it('never says zero minutes', () => {
    expect(left(5)).toBe('1 minute left');
    expect(span(3600)).toBe('1 hour');
    expect(span(3599)).toBe('1 hour');
    expect(span(3900)).toBe('1 hour 5 minutes');
  });
  it('writes a place in a film', () => {
    expect(place(4462)).toBe('1:14:22');
    expect(place(258)).toBe('4:18');
    expect(place(-3)).toBe('0:00');
  });
  it('survives a program without a length', () => {
    expect(through(10, 10, 12)).toBe(0);
    expect(through(0, 100, 250)).toBe(1);
  });
});

it('days and times inside a sentence', () => {
  expect(dateOf('2019-12-04')).toBe('Dec 4, 2019');
  expect(dateOf('soon')).toBe('soon');
  expect(midway('Tomorrow')).toBe('tomorrow');
  expect(midway('Saturday')).toBe('Saturday');
  expect(midway('5:06 PM')).toBe('5:06 PM');
});
