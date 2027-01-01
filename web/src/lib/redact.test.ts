import { describe, expect, it } from 'vite-plus/test';

import { redact } from './redact';

describe('redact', () => {
    it.each([
        ["curl -H 'X-Api-Key: 1234abcd' http://localhost", '1234abcd'],
        ["curl 'Secret-API-key' = '1234abcd'", '1234abcd'],
        ['{"password":"hunter2"}', 'hunter2'],
        ['{\\"api_key\\":\\"abcd9876\\"}', 'abcd9876'],
        ['Authorization: Bearer abc.def-ghi', 'abc.def-ghi'],
        ['Authorization: token abcdef123', 'abcdef123'],
        ['mysql://root:swordfish@127.0.0.1/app', 'swordfish'],
        ['sk-test-abcdefghijklmnop', 'abcdefghijklmnop'],
        ['mail crew@example.com now', 'crew@example.com'],
        ['078-05-1120', '078-05-1120'],
        ['QQ 12 34 56 C'.replace('QQ', 'AB'), '12 34 56'],
        ['4111 1111 1111 1111', '1111 1111'],
        ['cat /Users/jeanluc/notes.txt', 'jeanluc'],
        ['mysql --password hunter2', 'hunter2'],
    ])('masks the secret in %s', (text, secret) => {
        expect(redact(text)).not.toContain(secret);
    });

    it.each(['cargo test --workspace', 'input_tokens: 1200', 'src/actions/telemetry.rs:42', '2026-12-31 21:24:50'])(
        'leaves %s alone',
        (text) => {
            expect(redact(text)).toBe(text);
        },
    );
});
