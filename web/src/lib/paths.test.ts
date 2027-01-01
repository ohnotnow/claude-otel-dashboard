import { describe, expect, it } from 'vite-plus/test';

import { shortenPaths } from './paths';

describe('shortenPaths', () => {
    it.each([
        ['/Users/jeanluc/code/holodeck/src/main.go', 'src/main.go'],
        ['/home/jeanluc/code/Holodeck/src/main.go', 'src/main.go'],
        ['/srv/holodeck/main.go', 'main.go'],
        // The first match is the project, even if a folder inside it has the same name...
        ['/Users/jeanluc/holodeck/cmd/holodeck/main.go', 'cmd/holodeck/main.go'],
        ['/Users/holodeck/code/other/main.go', '~/code/other/main.go'],
        ['/Users/jeanluc/code/holodeck-old/main.go', '~/code/holodeck-old/main.go'],
        ['/private/tmp/notes.md', '/private/tmp/notes.md'],
        ['cd /Users/jeanluc/code/holodeck/src && ls "/Users/jeanluc"', 'cd ~/code/holodeck/src && ls "~"'],
        ['ls /backup/Users/jeanluc', 'ls /backup/Users/jeanluc'],
        ['Run the tests', 'Run the tests'],
    ])('shortens %s', (text, short) => {
        expect(shortenPaths(text, 'holodeck')).toBe(short);
    });

    it('only shortens the home folder when the project is unknown', () => {
        expect(shortenPaths('/Users/jeanluc/code/holodeck/main.go')).toBe('~/code/holodeck/main.go');
    });
});
