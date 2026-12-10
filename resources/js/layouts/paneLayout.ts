import { useCallback, useEffect, useState } from 'react';

export const STORAGE_KEY = 'cm-atlas-layout-v1';
export const COMPACT_QUERY = '(max-width: 1040px)';

export const LIMITS = {
    left: { min: 160, max: 480, initial: 260 },
    right: { min: 240, max: 640, initial: 360 },
    centerMin: 320,
} as const;

export interface PaneLayout {
    leftWidth: number;
    rightWidth: number;
    leftCollapsed: boolean;
    rightCollapsed: boolean;
}

const DEFAULTS: PaneLayout = {
    leftWidth: LIMITS.left.initial,
    rightWidth: LIMITS.right.initial,
    leftCollapsed: false,
    rightCollapsed: false,
};

export const clamp = (value: number, min: number, max: number) => Math.min(max, Math.max(min, value));

function load(): PaneLayout {
    try {
        const raw = window.localStorage.getItem(STORAGE_KEY);
        if (!raw) return DEFAULTS;
        const parsed: Partial<PaneLayout> = JSON.parse(raw) as Partial<PaneLayout>;
        return {
            leftWidth: clamp(Number(parsed.leftWidth) || DEFAULTS.leftWidth, LIMITS.left.min, LIMITS.left.max),
            rightWidth: clamp(Number(parsed.rightWidth) || DEFAULTS.rightWidth, LIMITS.right.min, LIMITS.right.max),
            leftCollapsed: parsed.leftCollapsed === true,
            rightCollapsed: parsed.rightCollapsed === true,
        };
    } catch {
        return DEFAULTS;
    }
}

function save(layout: PaneLayout) {
    try {
        window.localStorage.setItem(STORAGE_KEY, JSON.stringify(layout));
    } catch {
        // storage can be unavailable (private mode, blocked); the layout then lasts for the session only
    }
}

export function usePaneLayout() {
    const [layout, setLayout] = useState<PaneLayout>(load);

    useEffect(() => save(layout), [layout]);

    const update = useCallback((patch: Partial<PaneLayout>) => setLayout((current) => ({ ...current, ...patch })), []);

    return [layout, update] as const;
}

export function useCompact() {
    const [compact, setCompact] = useState(() => window.matchMedia(COMPACT_QUERY).matches);

    useEffect(() => {
        const query = window.matchMedia(COMPACT_QUERY);
        const onChange = () => setCompact(query.matches);
        query.addEventListener('change', onChange);
        onChange();
        return () => query.removeEventListener('change', onChange);
    }, []);

    return compact;
}
