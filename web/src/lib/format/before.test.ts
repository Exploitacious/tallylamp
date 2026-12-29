import { describe, expect, it } from 'vitest';
import { beforeWords } from './before';

const now = new Date(2026, 11, 23, 22, 0).getTime() / 1000;
const p = (hoursAgo: number, where?: string) => ({
  pos: 4864,
  dur: 6000,
  updated: now - hoursAgo * 3600,
  ...(where ? { where } : {}),
});

describe('the way back', () => {
  it('names the screen and the time', () => {
    expect(beforeWords(p(0.5, 'Living room'), 'Desk', now)).toEqual({
      label: 'Back to 1:21:04',
      note: 'where Living room was at 9:30 PM',
    });
  });
  it('says you for this screen, and the day when it was not today', () => {
    expect(beforeWords(p(24, 'Desk'), 'Desk', now).note).toBe('where you were yesterday at 10:00 PM');
  });
});
