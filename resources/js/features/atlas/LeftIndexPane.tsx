import { useMemo, useState } from 'react';

import type { DocumentRecord, SimulationRecord } from '../../types';

export type IndexGroupKey = 'overview' | 'flow' | 'data' | 'tech';

const GROUP_CONFIG: Array<{
    key: IndexGroupKey;
    label: string;
    categories: string[];
    defaultCollapsed: boolean;
}> = [
    {
        key: 'overview',
        label: '1. 全体像・ユースケース',
        categories: ['overview', 'usecase', 'architecture', 'guide'],
        defaultCollapsed: false,
    },
    {
        key: 'flow',
        label: '2. フロー・状態',
        categories: ['flow', 'statechart', 'sequence', 'diagram', 'design', 'spec', 'decision'],
        defaultCollapsed: false,
    },
    {
        key: 'data',
        label: '3. データ・権限仕様',
        categories: ['data', 'er', 'security', 'policy', 'api'],
        defaultCollapsed: false,
    },
    {
        key: 'tech',
        label: '4. 技術詳細・Skills',
        categories: ['skill', 'reference', 'runbook', 'mockup'],
        defaultCollapsed: true,
    },
];

function groupForCategory(category: string): IndexGroupKey {
    const lower = category.toLowerCase();
    for (const group of GROUP_CONFIG) {
        if (group.categories.includes(lower)) {
            return group.key;
        }
    }
    return 'tech';
}

function formatRemaining(expiresAt: string): string {
    const diffMs = new Date(expiresAt).getTime() - Date.now();
    if (diffMs <= 0) {
        return '期限切れ';
    }
    const mins = Math.ceil(diffMs / 60_000);
    if (mins < 60) {
        return `残り ${mins}分`;
    }
    const hours = Math.floor(mins / 60);
    return `残り ${hours}時間`;
}

interface LeftIndexPaneProps {
    documents: DocumentRecord[];
    simulations: SimulationRecord[];
    activeDocSlug: string | null;
    activeSimulationId: number | null;
    canEdit: boolean;
    onSelectDoc: (slug: string) => void;
    onSelectSimulation: (id: number) => void;
    onCreateDoc: () => void;
}

export default function LeftIndexPane({
    documents,
    simulations,
    activeDocSlug,
    activeSimulationId,
    canEdit,
    onSelectDoc,
    onSelectSimulation,
    onCreateDoc,
}: LeftIndexPaneProps) {
    const [search, setSearch] = useState('');
    const [collapsed, setCollapsed] = useState<Record<IndexGroupKey, boolean>>({
        overview: false,
        flow: false,
        data: false,
        tech: true,
    });

    const filteredDocs = useMemo(() => {
        const q = search.trim().toLowerCase();
        if (!q) {
            return documents;
        }
        return documents.filter((doc) => {
            const haystack = [doc.title, doc.slug, doc.summary, doc.category, ...(doc.tags ?? [])]
                .join(' ')
                .toLowerCase();
            return haystack.includes(q);
        });
    }, [documents, search]);

    const grouped = useMemo(() => {
        const map: Record<IndexGroupKey, DocumentRecord[]> = {
            overview: [],
            flow: [],
            data: [],
            tech: [],
        };
        for (const doc of filteredDocs) {
            map[groupForCategory(doc.category)].push(doc);
        }
        return map;
    }, [filteredDocs]);

    const isSearching = search.trim().length > 0;

    return (
        <aside
            data-testid="pane-left"
            aria-label="ドキュメント索引"
            className="flex min-h-0 min-w-0 flex-col overflow-hidden border-r border-[var(--ui-border)] bg-[var(--ui-card)]"
        >
            <div className="flex shrink-0 flex-col gap-2 border-b border-[var(--ui-border)] p-2.5">
                <input
                    type="search"
                    data-testid="index-search"
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    placeholder="図表・仕様を検索..."
                    aria-label="ドキュメント索引検索"
                    className="w-full rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2.5 py-1.5 text-[13px] text-[var(--ui-fg)] placeholder:text-[var(--ui-muted-fg)] focus:border-[var(--project-accent)] focus:outline-none"
                />
                {canEdit && (
                    <button
                        type="button"
                        data-testid="new-doc-button"
                        onClick={onCreateDoc}
                        className="w-full rounded-md bg-[var(--project-accent)] px-2.5 py-1.5 text-xs font-semibold text-white transition-opacity duration-150 hover:opacity-90"
                    >
                        + 新規ドキュメント
                    </button>
                )}
            </div>

            <div className="flex flex-1 flex-col gap-3 overflow-y-auto p-2">
                {GROUP_CONFIG.map((group) => {
                    const docs = grouped[group.key];
                    const isClosed = !isSearching && collapsed[group.key];
                    return (
                        <div key={group.key} data-testid={`index-group-${group.key}`}>
                            <button
                                type="button"
                                aria-expanded={!isClosed}
                                onClick={() => setCollapsed((prev) => ({ ...prev, [group.key]: !prev[group.key] }))}
                                className="flex w-full items-center justify-between rounded px-1.5 py-1 text-left text-xs font-semibold text-[var(--ui-muted-fg)] hover:text-[var(--ui-fg)]"
                            >
                                <span className="truncate">{group.label}</span>
                                <span className="shrink-0 tabular-nums">
                                    {isClosed ? `+ (${docs.length})` : docs.length}
                                </span>
                            </button>
                            {!isClosed && (
                                <ul className="mt-1 flex flex-col gap-0.5">
                                    {docs.length === 0 ? (
                                        <li className="px-2 py-1 text-xs text-[var(--ui-muted-fg)]/70">該当なし</li>
                                    ) : (
                                        docs.map((doc) => {
                                            const active = activeSimulationId === null && activeDocSlug === doc.slug;
                                            return (
                                                <li key={doc.id}>
                                                    <button
                                                        type="button"
                                                        data-testid={`doc-item-${doc.slug}`}
                                                        aria-current={active ? 'true' : undefined}
                                                        onClick={() => onSelectDoc(doc.slug)}
                                                        className={`flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-[13px] transition-colors duration-150 ${
                                                            active
                                                                ? 'font-semibold text-[var(--ui-fg)]'
                                                                : 'text-[var(--ui-fg)]/90 hover:bg-[var(--ui-secondary)]'
                                                        }`}
                                                        style={
                                                            active
                                                                ? {
                                                                      backgroundColor:
                                                                          'color-mix(in srgb, var(--project-accent) 18%, var(--ui-card))',
                                                                  }
                                                                : undefined
                                                        }
                                                    >
                                                        <span
                                                            className="shrink-0 text-[10px] font-mono uppercase text-[var(--ui-muted-fg)]"
                                                            style={
                                                                active ? { color: 'var(--project-accent)' } : undefined
                                                            }
                                                        >
                                                            {doc.format === 'html' ? 'HTML' : 'MD'}
                                                        </span>
                                                        <span className="truncate">{doc.title}</span>
                                                    </button>
                                                </li>
                                            );
                                        })
                                    )}
                                </ul>
                            )}
                        </div>
                    );
                })}

                {/* Separate Ephemeral Simulations Section */}
                <div data-testid="simulations-section" className="mt-2 border-t border-[var(--ui-border)] pt-3">
                    <div className="mb-1.5 flex items-center justify-between px-1.5 text-xs font-semibold text-[var(--ui-warning)]">
                        <span>一時シミュレーション</span>
                        <span className="tabular-nums">{simulations.length}</span>
                    </div>
                    {simulations.length === 0 ? (
                        <p className="px-2 text-xs text-[var(--ui-muted-fg)]">有効な一時案はありません</p>
                    ) : (
                        <ul className="flex flex-col gap-1">
                            {simulations.map((sim) => {
                                const active = activeSimulationId === sim.id;
                                return (
                                    <li key={sim.id}>
                                        <button
                                            type="button"
                                            data-testid={`sim-item-${sim.slug}`}
                                            aria-current={active ? 'true' : undefined}
                                            onClick={() => onSelectSimulation(sim.id)}
                                            className={`flex w-full flex-col gap-0.5 rounded-md border px-2 py-1.5 text-left text-[13px] transition-colors duration-150 ${
                                                active
                                                    ? 'border-[var(--ui-warning)] bg-[var(--ui-warning-surface)] font-semibold text-[var(--ui-fg)]'
                                                    : 'border-[var(--ui-border)] bg-[var(--ui-bg)] text-[var(--ui-fg)] hover:border-[var(--ui-warning)]/60'
                                            }`}
                                        >
                                            <span className="truncate">{sim.title}</span>
                                            <span className="flex items-center justify-between text-[11px] text-[var(--ui-warning)]">
                                                <span>{sim.format.toUpperCase()}</span>
                                                <span className="tabular-nums">{formatRemaining(sim.expires_at)}</span>
                                            </span>
                                        </button>
                                    </li>
                                );
                            })}
                        </ul>
                    )}
                </div>
            </div>
        </aside>
    );
}
