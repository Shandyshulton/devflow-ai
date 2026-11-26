/** @type {import('tailwindcss').Config} */
export default {
  darkMode: 'class',
  content: ['./index.html', './src/**/*.{js,ts,jsx,tsx}'],
  theme: {
    extend: {
      colors: {
        df: {
          bg: 'var(--df-bg)',
          surface: 'var(--df-surface)',
          raised: 'var(--df-raised)',
          hover: 'var(--df-hover)',
          border: 'var(--df-border)',
          'border-subtle': 'var(--df-border-subtle)',
          text: 'var(--df-text)',
          'text-secondary': 'var(--df-text-secondary)',
          'text-muted': 'var(--df-text-muted)',
          accent: 'var(--df-accent)',
          'accent-hover': 'var(--df-accent-hover)',
          success: 'var(--df-success)',
          warning: 'var(--df-warning)',
          danger: 'var(--df-danger)',
          info: 'var(--df-info)',
        },
      },
    },
  },
  plugins: [],
};
