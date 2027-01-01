const compact = new Intl.NumberFormat('en-GB', { notation: 'compact', maximumFractionDigits: 1 });
const clock = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', second: '2-digit' });
const shortClock = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' });
const dayAndClock = new Intl.DateTimeFormat('en-GB', { weekday: 'short', hour: '2-digit', minute: '2-digit' });

const dayAndMonth = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' });
const longDate = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long', year: 'numeric' });

export const fullDate = (value: string) => longDate.format(new Date(value));
export const count = (value: number) => compact.format(value);
export const shortTime = (value: string) => shortClock.format(new Date(value));
export const dayTime = (value: string) => dayAndClock.format(new Date(value));

/** To the second for today, such as 09:15:03. Other days need their date, such as 29 Dec 09:15. */
export function time(value: string | Date, now = new Date()): string {
    const at = new Date(value);
    if (at.toDateString() === now.toDateString()) return clock.format(at);

    return `${dayAndMonth.format(at)} ${shortClock.format(at)}`;
}

export function dollars(micros: number): string {
    const amount = micros / 1_000_000;

    return `$${amount.toFixed(amount !== 0 && Math.abs(amount) < 1 ? 3 : 2)}`;
}

export function duration(milliseconds: number): string {
    // Round before choosing the units, or just under two minutes becomes 1m 60s...
    const whole = Math.round(milliseconds);
    if (whole < 1000) return `${whole}ms`;

    const tenths = Math.round(whole / 100);
    if (tenths < 600) return `${(tenths / 10).toFixed(1)}s`;

    const seconds = Math.round(whole / 1000);

    return `${Math.floor(seconds / 60)}m ${seconds % 60}s`;
}

export const words = (name: string) => name.replaceAll(/[_.]/g, ' ');
