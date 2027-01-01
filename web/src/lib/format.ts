const compact = new Intl.NumberFormat('en-GB', { notation: 'compact', maximumFractionDigits: 1 });
const clock = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', second: '2-digit' });
const shortClock = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' });
const dayAndClock = new Intl.DateTimeFormat('en-GB', { weekday: 'short', hour: '2-digit', minute: '2-digit' });

const longDate = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long', year: 'numeric' });

export const fullDate = (value: string) => longDate.format(new Date(value));
export const count = (value: number) => compact.format(value);
export const time = (value: string | Date) => clock.format(new Date(value));
export const shortTime = (value: string) => shortClock.format(new Date(value));
export const dayTime = (value: string) => dayAndClock.format(new Date(value));

export function dollars(micros: number): string {
    const amount = micros / 1_000_000;

    return `$${amount.toFixed(amount !== 0 && Math.abs(amount) < 1 ? 3 : 2)}`;
}

export function duration(milliseconds: number): string {
    if (milliseconds < 1000) return `${Math.round(milliseconds)}ms`;
    if (milliseconds < 60_000) return `${(milliseconds / 1000).toFixed(1)}s`;

    return `${Math.floor(milliseconds / 60_000)}m ${Math.round((milliseconds % 60_000) / 1000)}s`;
}

export const words = (name: string) => name.replaceAll(/[_.]/g, ' ');
