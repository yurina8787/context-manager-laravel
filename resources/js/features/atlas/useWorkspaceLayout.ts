import { useCallback, useEffect, useRef, useState } from 'react';

export const LAYOUT_STORAGE_KEY = 'cm-atlas-layout-v1';

export type WorkspaceLayoutState = {
    leftWidth: number;
    rightWidth: number;
    leftCollapsed: boolean;
    rightCollapsed: boolean;
};

export const DEFAULT_LAYOUT: WorkspaceLayoutState = {
    leftWidth: 252,
    rightWidth: 308,
    leftCollapsed: false,
    rightCollapsed: false,
};

const MIN_LEFT = 180;
const MAX_LEFT = 460;
const MIN_RIGHT = 220;
const MAX_RIGHT = 520;
const COMPACT_BREAKPOINT = 1040;

function clamp(value: number, min: number, max: number): number {
    return Math.min(max, Math.max(min, Math.round(value)));
}

function loadLayout(): WorkspaceLayoutState {
    if (typeof window === 'undefined') {
        return DEFAULT_LAYOUT;
    }
    try {
        const raw = window.localStorage.getItem(LAYOUT_STORAGE_KEY);
        if (!raw) {
            return DEFAULT_LAYOUT;
        }
        const parsed = JSON.parse(raw) as Partial<WorkspaceLayoutState>;
        return {
            leftWidth:
                typeof parsed.leftWidth === 'number' && Number.isFinite(parsed.leftWidth)
                    ? clamp(parsed.leftWidth, MIN_LEFT, MAX_LEFT)
                    : DEFAULT_LAYOUT.leftWidth,
            rightWidth:
                typeof parsed.rightWidth === 'number' && Number.isFinite(parsed.rightWidth)
                    ? clamp(parsed.rightWidth, MIN_RIGHT, MAX_RIGHT)
                    : DEFAULT_LAYOUT.rightWidth,
            leftCollapsed: Boolean(parsed.leftCollapsed),
            rightCollapsed: Boolean(parsed.rightCollapsed),
        };
    } catch {
        return DEFAULT_LAYOUT;
    }
}

export function useWorkspaceLayout() {
    const [layout, setLayout] = useState<WorkspaceLayoutState>(loadLayout);
    const [isCompact, setIsCompact] = useState<boolean>(() =>
        typeof window !== 'undefined' ? window.innerWidth <= COMPACT_BREAKPOINT : false,
    );
    const [drawerOpen, setDrawerOpen] = useState(false);
    const [draggingSide, setDraggingSide] = useState<'left' | 'right' | null>(null);
    const dragRef = useRef<{ side: 'left' | 'right'; startX: number; startWidth: number } | null>(null);

    useEffect(() => {
        try {
            window.localStorage.setItem(LAYOUT_STORAGE_KEY, JSON.stringify(layout));
        } catch {
            // Ignore storage errors.
        }
    }, [layout]);

    useEffect(() => {
        if (typeof window === 'undefined') {
            return;
        }
        const mq = window.matchMedia(`(max-width: ${COMPACT_BREAKPOINT}px)`);
        const sync = () => {
            setIsCompact(mq.matches);
            if (!mq.matches) {
                setDrawerOpen(false);
            }
        };
        sync();
        mq.addEventListener('change', sync);
        return () => mq.removeEventListener('change', sync);
    }, []);

    useEffect(() => {
        if (!draggingSide) {
            return;
        }
        const onPointerMove = (e: PointerEvent) => {
            const drag = dragRef.current;
            if (!drag) {
                return;
            }
            const delta = e.clientX - drag.startX;
            if (drag.side === 'left') {
                setLayout((prev) => ({
                    ...prev,
                    leftWidth: clamp(drag.startWidth + delta, MIN_LEFT, MAX_LEFT),
                }));
            } else {
                setLayout((prev) => ({
                    ...prev,
                    rightWidth: clamp(drag.startWidth - delta, MIN_RIGHT, MAX_RIGHT),
                }));
            }
        };
        const onPointerUp = () => {
            dragRef.current = null;
            setDraggingSide(null);
        };
        window.addEventListener('pointermove', onPointerMove);
        window.addEventListener('pointerup', onPointerUp);
        window.addEventListener('pointercancel', onPointerUp);
        return () => {
            window.removeEventListener('pointermove', onPointerMove);
            window.removeEventListener('pointerup', onPointerUp);
            window.removeEventListener('pointercancel', onPointerUp);
        };
    }, [draggingSide]);

    const startLeftResize = useCallback(
        (e: React.PointerEvent<HTMLDivElement>) => {
            if (isCompact) {
                return;
            }
            e.preventDefault();
            e.currentTarget.setPointerCapture?.(e.pointerId);
            dragRef.current = { side: 'left', startX: e.clientX, startWidth: layout.leftWidth };
            setDraggingSide('left');
        },
        [isCompact, layout.leftWidth],
    );

    const startRightResize = useCallback(
        (e: React.PointerEvent<HTMLDivElement>) => {
            if (isCompact) {
                return;
            }
            e.preventDefault();
            e.currentTarget.setPointerCapture?.(e.pointerId);
            dragRef.current = { side: 'right', startX: e.clientX, startWidth: layout.rightWidth };
            setDraggingSide('right');
        },
        [isCompact, layout.rightWidth],
    );

    const resetLeftWidth = useCallback(() => {
        setLayout((prev) => ({ ...prev, leftWidth: DEFAULT_LAYOUT.leftWidth }));
    }, []);

    const resetRightWidth = useCallback(() => {
        setLayout((prev) => ({ ...prev, rightWidth: DEFAULT_LAYOUT.rightWidth }));
    }, []);

    const nudgeLeft = useCallback((delta: number) => {
        setLayout((prev) => ({ ...prev, leftWidth: clamp(prev.leftWidth + delta, MIN_LEFT, MAX_LEFT) }));
    }, []);

    const nudgeRight = useCallback((delta: number) => {
        setLayout((prev) => ({ ...prev, rightWidth: clamp(prev.rightWidth + delta, MIN_RIGHT, MAX_RIGHT) }));
    }, []);

    const toggleLeft = useCallback(() => {
        if (isCompact) {
            setDrawerOpen((open) => !open);
            return;
        }
        setLayout((prev) => ({ ...prev, leftCollapsed: !prev.leftCollapsed }));
    }, [isCompact]);

    const toggleRight = useCallback(() => {
        setLayout((prev) => ({ ...prev, rightCollapsed: !prev.rightCollapsed }));
    }, []);

    return {
        layout,
        isCompact,
        drawerOpen,
        setDrawerOpen,
        draggingSide,
        startLeftResize,
        startRightResize,
        resetLeftWidth,
        resetRightWidth,
        nudgeLeft,
        nudgeRight,
        toggleLeft,
        toggleRight,
    };
}
