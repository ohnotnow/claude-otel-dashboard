import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig, lazyPlugins } from 'vite-plus';

export default defineConfig({
    root: 'web',
    lint: {
        ignorePatterns: ['web/dist/**'],
        options: { denyWarnings: true, typeAware: true, typeCheck: true },
    },
    fmt: {
        printWidth: 120,
        tabWidth: 4,
        singleQuote: true,
        ignorePatterns: ['**/*.md', 'web/dist/**', '.github/**'],
    },
    plugins: lazyPlugins(() => [react(), tailwindcss()]),
    server: {
        // npm run dev shows the pages from here and everything else from the running dashboard...
        proxy: { '/api': 'http://127.0.0.1:1701' },
    },
});
