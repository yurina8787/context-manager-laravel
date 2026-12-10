import '../css/app.css';
import { createInertiaApp } from '@inertiajs/react';

import { applyTheme } from './lib/theme';

try {
    const saved = window.localStorage.getItem('cm-atlas-theme-v1');
    applyTheme(saved === 'light' ? 'light' : 'dark');
} catch {
    applyTheme('dark');
}

void createInertiaApp({
    serverHead: true,
    progress: {
        color: '#3b82f6',
    },
});
