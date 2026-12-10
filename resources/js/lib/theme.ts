import { useCallback, useEffect, useState } from 'react';

export type ThemeMode = 'dark' | 'light';

const THEME_STORAGE_KEY = 'cm-atlas-theme-v1';

export const ACCENT_PRESETS = [
    { name: 'Blue', hex: '#3b82f6' },
    { name: 'Emerald', hex: '#10b981' },
    { name: 'Violet', hex: '#8b5cf6' },
    { name: 'Amber', hex: '#f59e0b' },
    { name: 'Rose', hex: '#f43f5e' },
    { name: 'Cyan', hex: '#06b6d4' },
    { name: 'Orange', hex: '#f97316' },
    { name: 'Indigo', hex: '#6366f1' },
] as const;

function readStoredTheme(): ThemeMode {
    if (typeof window === 'undefined') {
        return 'dark';
    }
    try {
        const stored = window.localStorage.getItem(THEME_STORAGE_KEY);
        if (stored === 'light' || stored === 'dark') {
            return stored;
        }
    } catch {
        // Ignore storage errors in restricted contexts.
    }
    return 'dark';
}

export function applyTheme(theme: ThemeMode): void {
    if (typeof document !== 'undefined') {
        document.documentElement.dataset.theme = theme;
    }
}

export function useTheme() {
    const [theme, setTheme] = useState<ThemeMode>(readStoredTheme);

    useEffect(() => {
        applyTheme(theme);
        try {
            window.localStorage.setItem(THEME_STORAGE_KEY, theme);
        } catch {
            // Ignore storage errors.
        }
    }, [theme]);

    const toggleTheme = useCallback(() => {
        setTheme((prev) => (prev === 'dark' ? 'light' : 'dark'));
    }, []);

    return { theme, setTheme, toggleTheme };
}
