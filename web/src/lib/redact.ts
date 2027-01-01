const MASK = '••••••';

const PATTERNS: [RegExp, string][] = [
    [/-----BEGIN [^-]+-----[\s\S]*?(-----END [^-]+-----|$)/g, MASK],
    [/\b(?:sk|pk|rk)[-_][\w-]{12,}/g, MASK],
    [/\b(?:gh[pousr]_|github_pat_|glpat-|xox[abprs]-)[\w-]{10,}/g, MASK],
    [/\b(?:AKIA|ASIA)[A-Z0-9]{16}\b/g, MASK],
    [/\beyJ[\w-]+\.[\w-]+\.[\w-]*/g, MASK],
    [/(\bauthorization\\?["']?\s*[:=]\s*\\?["']?)(?:[a-z]+\s+)?[^\s"'\\]+/gi, `$1${MASK}`],
    [/\b(bearer|basic)\s+[\w.~+/=-]+/gi, `$1 ${MASK}`],
    [/(--?[\w-]*(?:api-?key|token|secret|passw(?:or)?d)[\w-]*\s+["']?)[^\s"']+/gi, `$1${MASK}`],
    [
        /([\w-]*(?:api[_-]?key|token(?!s)|secret|passw(?:or)?d|passwd|credential|cookie)[\w-]*\\?["']?\s*[:=]\s*\\?["']?)[^\s"'\\,;&]+/gi,
        `$1${MASK}`,
    ],
    [/(\b[a-z][\w+.-]*:\/\/[^\s:/@]*:)[^\s@/]+@/gi, `$1${MASK}@`],
    [/[\w.+-]+@[\w-]+(?:\.[\w-]+)+/g, MASK],
    [/\b\d{3}-\d{2}-\d{4}\b/g, MASK],
    [/\b[A-CEGHJ-PR-TW-Z]{2} ?\d{2} ?\d{2} ?\d{2} ?[A-D]\b/gi, MASK],
    [/\b(?:\d[ -]?){13,19}\b/g, MASK],
    [/(\/(?:Users|home)\/)[^/\s"']+/g, `$1${MASK}`],
];

const PERSONAL_KEYS = /^(user|organization|host)\.|token$|secret|password/i;

/** A best effort: it only catches secrets that look like secrets. */
export function redact(text: string): string {
    return PATTERNS.reduce((redacted, [pattern, mask]) => redacted.replace(pattern, mask), text);
}

export const isPersonal = (key: string) => PERSONAL_KEYS.test(key);
