import { expect, it } from 'vite-plus/test';

import { duration, time } from './format';

it.each([
    [7.4, '7ms'],
    [999.6, '1.0s'],
    [6400, '6.4s'],
    [59_949, '59.9s'],
    [59_970, '1m 0s'],
    [119_600, '2m 0s'],
    [780_000, '13m 0s'],
])('shows %d milliseconds as %s', (milliseconds, expected) => {
    expect(duration(milliseconds)).toBe(expected);
});

it('only leaves out the date for today', () => {
    const now = new Date(2027, 0, 1, 12);

    expect(time(new Date(2027, 0, 1, 9, 15, 3), now)).toBe('09:15:03');
    expect(time(new Date(2026, 11, 31, 23, 59, 59), now)).toBe('31 Dec 23:59');
});
