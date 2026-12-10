import { Link, usePage } from '@inertiajs/react';
import { useRef } from 'react';
import type { ReactNode } from 'react';

import ErCanvas from '../components/ErCanvas';
import Splitter from '../components/Splitter';
import { LIMITS, clamp, useCompact, usePaneLayout } from './paneLayout';

interface DocSummary {
    slug: string;
    title: string;
    format: 'markdown' | 'html';
}

interface SharedProps {
    docs?: DocSummary[];
    doc?: DocSummary;
    [key: string]: unknown;
}

const RAIL = 28;
const SPLIT = 6;
const COMPACT_LEFT = 200;
const COMPACT_RIGHT_HEIGHT = 280;

export default function WorkspaceLayout({ children }: { children: ReactNode }) {
    const { props, url } = usePage<SharedProps>();
    const [layout, update] = usePaneLayout();
    const compact = useCompact();
    const root = useRef<HTMLDivElement>(null);

    const docs = props.docs ?? [];
    // The stored rightCollapsed flag is never touched by the html auto-hide, so the user's choice survives.
    const autoHidden = props.doc?.format === 'html';
    const rightHidden = layout.rightCollapsed || autoHidden;

    function maxFor(side: 'left' | 'right') {
        const total = root.current?.clientWidth ?? 1440;
        const other =
            side === 'left' ? (rightHidden ? 0 : layout.rightWidth) : layout.leftCollapsed ? 0 : layout.leftWidth;
        return Math.min(LIMITS[side].max, total - other - LIMITS.centerMin - SPLIT * 2);
    }

    const resize = (side: 'left' | 'right') => (width: number) =>
        update(
            side === 'left'
                ? { leftWidth: clamp(width, LIMITS.left.min, maxFor('left')) }
                : { rightWidth: clamp(width, LIMITS.right.min, maxFor('right')) },
        );

    const left = layout.leftCollapsed ? 0 : compact ? COMPACT_LEFT : layout.leftWidth;
    const right = rightHidden ? 0 : layout.rightWidth;
    const leftSplit = layout.leftCollapsed ? RAIL : SPLIT;
    const rightSplit = rightHidden ? (autoHidden ? 0 : RAIL) : SPLIT;

    const style = compact
        ? {
              gridTemplateColumns: `${left}px ${leftSplit}px 1fr`,
              gridTemplateRows: `1fr ${rightHidden ? 0 : COMPACT_RIGHT_HEIGHT}px`,
              gridTemplateAreas: '"left lsplit center" "right right right"',
          }
        : {
              gridTemplateColumns: `${left}px ${leftSplit}px minmax(0,1fr) ${rightSplit}px ${right}px`,
              gridTemplateAreas: '"left lsplit center rsplit right"',
          };

    return (
        <div className="flex h-screen flex-col text-sm text-gray-900">
            <header className="flex items-center gap-4 border-b border-gray-200 px-3 py-2">
                <strong>Context Atlas spike</strong>
                <Link href="/spike/docs/overview" className="text-blue-700 underline" data-testid="nav-docs">
                    Docs
                </Link>
                <Link href="/spike/about" className="text-blue-700 underline" data-testid="nav-about">
                    About
                </Link>
                <Link href="/admin/settings" className="text-blue-700 underline" data-testid="nav-admin">
                    Admin
                </Link>
                <span className="ml-auto text-gray-500" data-testid="current-url">
                    {url}
                </span>
            </header>

            <div
                ref={root}
                data-testid="workspace"
                data-compact={compact}
                data-right-state={layout.rightCollapsed ? 'collapsed' : autoHidden ? 'auto-hidden' : 'visible'}
                className="grid min-h-0 flex-1 overflow-hidden"
                style={style}
            >
                <aside
                    data-testid="pane-left"
                    hidden={layout.leftCollapsed}
                    className="flex min-w-0 flex-col overflow-hidden border-r border-gray-200"
                    style={{ gridArea: 'left' }}
                >
                    <div className="flex items-center justify-between border-b border-gray-200 px-2 py-1">
                        <span className="font-medium">Documents</span>
                        <button
                            type="button"
                            data-testid="collapse-left"
                            aria-label="Collapse left pane"
                            className="rounded border border-gray-300 px-2 hover:bg-gray-50"
                            onClick={() => update({ leftCollapsed: true })}
                        >
                            ‹
                        </button>
                    </div>
                    <nav className="flex flex-col overflow-auto p-2">
                        {docs.map((d) => (
                            <Link
                                key={d.slug}
                                href={`/spike/docs/${d.slug}`}
                                data-testid={`doc-link-${d.slug}`}
                                className={`rounded px-2 py-1 hover:bg-gray-100 ${props.doc?.slug === d.slug ? 'bg-gray-100 font-medium' : ''}`}
                            >
                                {d.title} <span className="text-xs text-gray-500">[{d.format}]</span>
                            </Link>
                        ))}
                    </nav>
                </aside>

                <div style={{ gridArea: 'lsplit' }} className="relative">
                    {layout.leftCollapsed ? (
                        <button
                            type="button"
                            data-testid="expand-left"
                            aria-label="Expand left pane"
                            className="h-full w-full border-r border-gray-200 bg-gray-50 hover:bg-gray-100"
                            onClick={() => update({ leftCollapsed: false })}
                        >
                            ›
                        </button>
                    ) : (
                        <Splitter
                            side="left"
                            width={layout.leftWidth}
                            disabled={compact}
                            onResize={resize('left')}
                            onReset={() => update({ leftWidth: LIMITS.left.initial })}
                        />
                    )}
                </div>

                <main data-testid="pane-center" className="min-w-0 overflow-auto" style={{ gridArea: 'center' }}>
                    {children}
                </main>

                {!compact && (
                    <div style={{ gridArea: 'rsplit' }} hidden={autoHidden}>
                        {layout.rightCollapsed ? (
                            <button
                                type="button"
                                data-testid="expand-right"
                                aria-label="Expand right pane"
                                className="h-full w-full border-l border-gray-200 bg-gray-50 hover:bg-gray-100"
                                onClick={() => update({ rightCollapsed: false })}
                            >
                                ‹
                            </button>
                        ) : (
                            <Splitter
                                side="right"
                                width={layout.rightWidth}
                                disabled={false}
                                onResize={resize('right')}
                                onReset={() => update({ rightWidth: LIMITS.right.initial })}
                            />
                        )}
                    </div>
                )}

                {/* Stays mounted while hidden so the ER canvas keeps its zoom and pan. */}
                <aside
                    data-testid="pane-right"
                    hidden={rightHidden}
                    className="flex min-w-0 flex-col overflow-hidden border-l border-gray-200"
                    style={{ gridArea: 'right' }}
                >
                    <div className="flex items-center justify-between border-b border-gray-200 px-2 py-1">
                        <span className="font-medium">ER canvas</span>
                        <button
                            type="button"
                            data-testid="collapse-right"
                            aria-label="Collapse right pane"
                            className="rounded border border-gray-300 px-2 hover:bg-gray-50"
                            onClick={() => update({ rightCollapsed: true })}
                        >
                            ›
                        </button>
                    </div>
                    <div className="min-h-0 flex-1">
                        <ErCanvas />
                    </div>
                </aside>
            </div>
        </div>
    );
}
