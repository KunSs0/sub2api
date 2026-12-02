/** @type {import('tailwindcss').Config} */

// All theme colors resolve to CSS variables defined in src/styles/pixel-theme.css.
// Adjust the variables there to re-theme the whole app; this file stays untouched.
const SCALE = [50, 100, 200, 300, 400, 500, 600, 700, 800, 900, 950]
const palette = (name) =>
  Object.fromEntries(SCALE.map((step) => [step, `rgb(var(--px-${name}-${step}) / <alpha-value>)`]))

export default {
  content: ['./index.html', './src/**/*.{vue,js,ts,jsx,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        // Warm pixel palette
        primary: palette('primary'),
        accent: palette('accent'),
        gray: palette('gray'),
        dark: palette('dark'),
        white: 'rgb(var(--px-white) / <alpha-value>)',
        black: 'rgb(var(--px-black) / <alpha-value>)'
      },
      fontFamily: {
        sans: [
          'Fusion Pixel',
          'ui-monospace',
          'SFMono-Regular',
          'Menlo',
          'Consolas',
          'PingFang SC',
          'Microsoft YaHei',
          'sans-serif'
        ],
        pixel: ['Fusion Pixel', 'ui-monospace', 'SFMono-Regular', 'monospace'],
        mono: ['ui-monospace', 'SFMono-Regular', 'Menlo', 'Monaco', 'Consolas', 'monospace']
      },
      // Pixel UI is square: every radius collapses to 0, pills stay round.
      borderRadius: {
        none: '0',
        sm: '0',
        DEFAULT: '0',
        md: '0',
        lg: '0',
        xl: '0',
        '2xl': '0',
        '3xl': '0',
        '4xl': '0',
        full: '9999px'
      },
      // Hard offset shadows instead of soft blurs.
      boxShadow: {
        sm: '0 2px 0 0 rgb(var(--px-shadow) / 0.45)',
        DEFAULT: '0 3px 0 0 rgb(var(--px-shadow) / 0.6)',
        md: '0 4px 0 0 rgb(var(--px-shadow) / 0.7)',
        lg: '0 6px 0 0 rgb(var(--px-shadow) / 0.8)',
        xl: '0 8px 0 0 rgb(var(--px-shadow) / 0.85)',
        '2xl': '0 10px 0 0 rgb(var(--px-shadow) / 0.9)',
        inner: 'inset 0 2px 0 0 rgb(var(--px-shadow) / 0.25)',
        none: 'none',
        glass: '0 4px 0 0 rgb(var(--px-shadow) / 0.5)',
        'glass-sm': '0 2px 0 0 rgb(var(--px-shadow) / 0.4)',
        glow: '0 0 0 3px rgb(var(--px-primary-500) / 0.35)',
        'glow-lg': '0 0 0 6px rgb(var(--px-primary-500) / 0.25)',
        card: '0 4px 0 0 rgb(var(--px-shadow) / 0.7)',
        'card-hover': '0 7px 0 0 rgb(var(--px-shadow) / 0.8)',
        'inner-glow': 'inset 0 2px 0 rgb(var(--px-white) / 0.6)'
      },
      backgroundImage: {
        'gradient-radial': 'radial-gradient(var(--tw-gradient-stops))',
        'gradient-primary':
          'linear-gradient(135deg, rgb(var(--px-primary-500)) 0%, rgb(var(--px-primary-600)) 100%)',
        'gradient-dark':
          'linear-gradient(135deg, rgb(var(--px-dark-800)) 0%, rgb(var(--px-dark-950)) 100%)',
        'gradient-glass':
          'linear-gradient(135deg, rgb(var(--px-white) / 0.8) 0%, rgb(var(--px-white) / 0.5) 100%)',
        'pixel-grid':
          'linear-gradient(to right, rgb(var(--px-grid) / 0.16) 1px, transparent 1px), linear-gradient(to bottom, rgb(var(--px-grid) / 0.16) 1px, transparent 1px)',
        'mesh-gradient':
          'radial-gradient(at 40% 20%, rgb(var(--px-primary-500) / 0.1) 0px, transparent 50%), radial-gradient(at 80% 0%, rgb(var(--px-accent-500) / 0.08) 0px, transparent 50%), radial-gradient(at 0% 50%, rgb(var(--px-primary-500) / 0.06) 0px, transparent 50%)'
      },
      animation: {
        'fade-in': 'fadeIn 0.3s ease-out',
        'slide-up': 'slideUp 0.3s ease-out',
        'slide-down': 'slideDown 0.3s ease-out',
        'slide-in-right': 'slideInRight 0.3s ease-out',
        'scale-in': 'scaleIn 0.2s ease-out',
        'pulse-slow': 'pulse 3s cubic-bezier(0.4, 0, 0.6, 1) infinite',
        shimmer: 'shimmer 2s linear infinite',
        glow: 'glow 2s ease-in-out infinite alternate'
      },
      keyframes: {
        fadeIn: {
          '0%': { opacity: '0' },
          '100%': { opacity: '1' }
        },
        slideUp: {
          '0%': { opacity: '0', transform: 'translateY(10px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' }
        },
        slideDown: {
          '0%': { opacity: '0', transform: 'translateY(-10px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' }
        },
        slideInRight: {
          '0%': { opacity: '0', transform: 'translateX(20px)' },
          '100%': { opacity: '1', transform: 'translateX(0)' }
        },
        scaleIn: {
          '0%': { opacity: '0', transform: 'scale(0.95)' },
          '100%': { opacity: '1', transform: 'scale(1)' }
        },
        shimmer: {
          '0%': { backgroundPosition: '-200% 0' },
          '100%': { backgroundPosition: '200% 0' }
        },
        glow: {
          '0%': { boxShadow: '0 0 0 2px rgb(var(--px-primary-500) / 0.25)' },
          '100%': { boxShadow: '0 0 0 5px rgb(var(--px-primary-500) / 0.12)' }
        }
      },
      backdropBlur: {
        xs: '2px'
      }
    }
  },
  plugins: []
}
