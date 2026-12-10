import { useCallback, useEffect, useRef, useState } from 'react';

import type { FocusHighlightEvent } from '../../types';

const FOLLOW_AI_STORAGE_KEY = 'cm-atlas-follow-ai-v1';

function readStoredFollowAI(): boolean {
    if (typeof window === 'undefined') {
        return false;
    }
    try {
        return window.localStorage.getItem(FOLLOW_AI_STORAGE_KEY) === 'true';
    } catch {
        return false;
    }
}

export function useFocusHighlight(projectSlug: string, onApply: (event: FocusHighlightEvent) => void) {
    const [followAI, setFollowAIState] = useState<boolean>(readStoredFollowAI);
    const [activeHighlight, setActiveHighlight] = useState<FocusHighlightEvent | null>(null);
    const followAIRef = useRef(followAI);
    followAIRef.current = followAI;

    const onApplyRef = useRef(onApply);
    onApplyRef.current = onApply;

    const lastSeenIssuedAtRef = useRef<string | null>(null);

    const setFollowAI = useCallback((next: boolean) => {
        setFollowAIState(next);
        try {
            window.localStorage.setItem(FOLLOW_AI_STORAGE_KEY, next ? 'true' : 'false');
        } catch {
            // Ignore storage failures in private browsing.
        }
    }, []);

    const toggleFollowAI = useCallback(() => {
        setFollowAI(!followAIRef.current);
    }, [setFollowAI]);

    const dismissHighlight = useCallback(() => {
        setActiveHighlight(null);
    }, []);

    useEffect(() => {
        setActiveHighlight(null);
        lastSeenIssuedAtRef.current = null;
        if (typeof window === 'undefined' || typeof EventSource === 'undefined') {
            return;
        }

        const source = new EventSource(`/projects/${encodeURIComponent(projectSlug)}/focus-events`);
        const handleFocus = (raw: MessageEvent) => {
            try {
                const event = JSON.parse(String(raw.data)) as FocusHighlightEvent;
                if (!event || typeof event.view !== 'string') {
                    return;
                }
                const expiresMs = Date.parse(event.expiresAt);
                if (!Number.isNaN(expiresMs) && expiresMs <= Date.now()) {
                    return;
                }
                const eventKey = raw.lastEventId || event.issuedAt;
                if (eventKey && lastSeenIssuedAtRef.current === eventKey) {
                    return;
                }
                lastSeenIssuedAtRef.current = eventKey || null;
                setActiveHighlight(event);
                if (followAIRef.current) {
                    onApplyRef.current(event);
                }
            } catch {
                // Ignore malformed SSE payloads.
            }
        };

        source.addEventListener('focus', handleFocus as EventListener);
        return () => {
            source.removeEventListener('focus', handleFocus as EventListener);
            source.close();
        };
    }, [projectSlug]);

    // Auto-expire highlight once its TTL elapses.
    useEffect(() => {
        if (!activeHighlight) {
            return;
        }
        const expiresMs = Date.parse(activeHighlight.expiresAt);
        if (Number.isNaN(expiresMs)) {
            return;
        }
        const remaining = expiresMs - Date.now();
        if (remaining <= 0) {
            setActiveHighlight(null);
            return;
        }
        const timer = window.setTimeout(() => {
            setActiveHighlight(null);
        }, remaining);
        return () => window.clearTimeout(timer);
    }, [activeHighlight]);

    return {
        followAI,
        setFollowAI,
        toggleFollowAI,
        activeHighlight,
        dismissHighlight,
    };
}
