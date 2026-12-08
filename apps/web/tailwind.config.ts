import type { Config } from 'tailwindcss';

const config: Config = {
    content: ['./app/**/*.{ts,tsx}', './lib/**/*.{ts,tsx}'],
    theme: {
        extend: {
            colors: {
                primary: 'var(--primary)',
                accent: 'var(--accent)',
                muted: 'var(--text-muted)',
                main: 'var(--text-main)',
                danger: 'var(--danger)',
                warning: 'var(--warning)',
            },
            fontFamily: {
                mono: ['var(--font-mono)'],
                sans: ['var(--font-main)'],
            },
        },
    },
    plugins: [],
};

export default config;
