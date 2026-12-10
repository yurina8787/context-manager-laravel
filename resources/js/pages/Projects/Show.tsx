import { Head, router, usePage } from '@inertiajs/react';
import { type CSSProperties, useCallback, useEffect, useMemo, useRef, useState } from 'react';

import TopNav from '../../components/TopNav';
import { dangerButton, primaryButton, secondaryButton } from '../../components/ui';
import DocumentModal from '../../features/atlas/DocumentModal';
import ErCanvas from '../../features/atlas/ErCanvas';
import FollowAIBanner from '../../features/atlas/FollowAIBanner';
import HtmlSandboxFrame from '../../features/atlas/HtmlSandboxFrame';
import KanbanBoard from '../../features/atlas/KanbanBoard';
import LeftIndexPane from '../../features/atlas/LeftIndexPane';
import MarkdownStage, { extractMermaidBlocks } from '../../features/atlas/MarkdownStage';
import MermaidDiagram from '../../features/atlas/MermaidDiagram';
import PromoteSimulationModal from '../../features/atlas/PromoteSimulationModal';
import RightInspector, { type InspectorTab } from '../../features/atlas/RightInspector';
import { erLayerOf, nodeSuggestions } from '../../features/atlas/taskLinks';
import { useFocusHighlight } from '../../features/atlas/useFocusHighlight';
import { useWorkspaceLayout } from '../../features/atlas/useWorkspaceLayout';
import { apiJson } from '../../lib/api';
import type {
    AtlasSnapshot,
    DocumentRecord,
    FocusHighlightEvent,
    Project,
    ProjectMember,
    ProjectSummary,
    SharedProps,
    SimulationRecord,
    TaskRecord,
} from '../../types';

type StageTab = 'visual' | 'gallery' | 'data-er' | 'system-er' | 'html-mocks' | 'tasks';

interface Props {
    project: Project;
    projects: ProjectSummary[];
    documents: DocumentRecord[];
    atlas: AtlasSnapshot;
    simulations: SimulationRecord[];
    members: ProjectMember[];
    tasks: TaskRecord[];
    can: {
        manage: boolean;
        manageMembers: boolean;
        editContent: boolean;
        promoteSimulation: boolean;
        syncGit: boolean;
        configureGitHub: boolean;
        syncGitHub: boolean;
        admin: boolean;
    };
    hasGitSync: boolean;
}

export default function Show({
    project,
    projects,
    documents,
    atlas,
    simulations,
    members,
    tasks,
    can,
    hasGitSync,
}: Props) {
    const { auth } = usePage<SharedProps>().props;
    const {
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
    } = useWorkspaceLayout();

    const [stageTab, setStageTab] = useState<StageTab>('visual');
    const [activeDocSlug, setActiveDocSlug] = useState<string | null>(() => documents[0]?.slug ?? null);
    const [activeSimulationId, setActiveSimulationId] = useState<number | null>(null);
    const [inspectorTab, setInspectorTab] = useState<InspectorTab>('detail');
    const [selectedNode, setSelectedNode] = useState<string | null>(null);
    const [docModalState, setDocModalState] = useState<{ open: boolean; editing: DocumentRecord | null }>({
        open: false,
        editing: null,
    });
    const [promoteModalSim, setPromoteModalSim] = useState<SimulationRecord | null>(null);
    const [syncMessage, setSyncMessage] = useState<string | null>(null);
    const [syncing, setSyncing] = useState(false);
    // Targets outlined by a task's 1-click jump; an AI highlight takes precedence while it lasts.
    const [jumpTargets, setJumpTargets] = useState<string[]>([]);
    const [jumpNonce, setJumpNonce] = useState(0);
    const pendingDocSlugRef = useRef<string | null>(null);

    const applyFocusHighlight = useCallback(
        (event: FocusHighlightEvent) => {
            setActiveSimulationId(null);
            if (event.docId) {
                pendingDocSlugRef.current = event.docId;
                setActiveDocSlug(event.docId);
                const existing = documents.find((d) => d.slug === event.docId);
                const needsRefresh =
                    !existing ||
                    (Boolean(event.issuedAt) &&
                        !Number.isNaN(Date.parse(event.issuedAt)) &&
                        Date.parse(event.issuedAt) > Date.parse(existing.updated_at));
                if (needsRefresh) {
                    router.reload({
                        only: ['documents', 'atlas', 'simulations'],
                        onSuccess: () => {
                            pendingDocSlugRef.current = null;
                            setActiveDocSlug(event.docId);
                        },
                        onError: () => {
                            pendingDocSlugRef.current = null;
                        },
                    });
                } else {
                    pendingDocSlugRef.current = null;
                }
            }
            if (event.view === 'data') {
                setStageTab('data-er');
            } else if (event.view === 'system') {
                setStageTab('system-er');
            } else if (event.view === 'diagram') {
                setStageTab(event.docId ? 'visual' : 'gallery');
            } else if (event.view === 'tasks') {
                setStageTab('tasks');
            } else {
                setStageTab('visual');
            }
            if (event.targets && event.targets.length > 0) {
                setSelectedNode(event.targets[0]);
            }
        },
        [documents],
    );

    const { followAI, toggleFollowAI, activeHighlight, dismissHighlight } = useFocusHighlight(
        project.slug,
        applyFocusHighlight,
    );
    const highlightedTargets = activeHighlight ? (activeHighlight.targets ?? []) : jumpTargets;

    // Sync per-project accent color into CSS custom property immediately.
    useEffect(() => {
        const accent = project.accent_color || '#3b82f6';
        document.documentElement.style.setProperty('--project-accent', accent);
        return () => {
            document.documentElement.style.removeProperty('--project-accent');
        };
    }, [project.accent_color]);

    // Keep active selection coherent when project/documents/simulations reload.
    useEffect(() => {
        if (activeSimulationId !== null && !simulations.some((s) => s.id === activeSimulationId)) {
            setActiveSimulationId(null);
        }
    }, [simulations, activeSimulationId]);

    useEffect(() => {
        const pending = pendingDocSlugRef.current;
        if (pending) {
            if (documents.some((d) => d.slug === pending)) {
                pendingDocSlugRef.current = null;
                setActiveDocSlug(pending);
            }
            return;
        }
        if (activeDocSlug && documents.some((d) => d.slug === activeDocSlug)) {
            return;
        }
        setActiveDocSlug(documents[0]?.slug ?? null);
    }, [documents, activeDocSlug]);

    const activeDoc = useMemo(
        () => (activeDocSlug ? (documents.find((d) => d.slug === activeDocSlug) ?? null) : null),
        [documents, activeDocSlug],
    );
    const activeSim = useMemo(
        () => (activeSimulationId !== null ? (simulations.find((s) => s.id === activeSimulationId) ?? null) : null),
        [simulations, activeSimulationId],
    );

    const htmlDocs = useMemo(() => documents.filter((d) => d.format === 'html'), [documents]);
    const [selectedHtmlMockSlug, setSelectedHtmlMockSlug] = useState<string | null>(() => htmlDocs[0]?.slug ?? null);

    useEffect(() => {
        if (selectedHtmlMockSlug && htmlDocs.some((d) => d.slug === selectedHtmlMockSlug)) {
            return;
        }
        setSelectedHtmlMockSlug(htmlDocs[0]?.slug ?? null);
    }, [htmlDocs, selectedHtmlMockSlug]);

    const allMermaidDiagrams = useMemo(() => {
        const items: Array<{ doc: DocumentRecord; code: string; label: string; index: number }> = [];
        for (const doc of documents) {
            if (doc.format !== 'markdown') {
                continue;
            }
            for (const block of extractMermaidBlocks(doc.body)) {
                items.push({ doc, code: block.code, label: block.label, index: block.index });
            }
        }
        return items;
    }, [documents]);

    // Auto-hide right inspector when viewing HTML format WITHOUT mutating persisted rightCollapsed.
    const activeIsHtml =
        (stageTab === 'visual' &&
            ((activeSim !== null && activeSim.format === 'html') ||
                (activeSim === null && activeDoc?.format === 'html'))) ||
        stageTab === 'html-mocks';
    const stageIsWide = activeIsHtml || stageTab === 'tasks';
    const effectiveRightHidden = layout.rightCollapsed || stageIsWide;
    const effectiveLeftHidden = !isCompact && layout.leftCollapsed;

    function handleSelectDoc(slug: string) {
        setActiveSimulationId(null);
        setActiveDocSlug(slug);
        setStageTab('visual');
        setSelectedNode(null);
        setJumpTargets([]);
        if (isCompact) {
            setDrawerOpen(false);
        }
    }

    function handleSelectSimulation(id: number) {
        setActiveSimulationId(id);
        setStageTab('visual');
        setSelectedNode(null);
        if (isCompact) {
            setDrawerOpen(false);
        }
    }

    const handleSelectAnchor = useCallback(
        (anchor: string, docSlug?: string) => {
            if (docSlug && documents.some((d) => d.slug === docSlug)) {
                setActiveSimulationId(null);
                setActiveDocSlug(docSlug);
            }
            setSelectedNode(anchor);
            if (!activeIsHtml || docSlug) {
                setInspectorTab('comments');
            }
        },
        [activeIsHtml, documents],
    );

    const taskNodeSuggestions = useMemo(() => nodeSuggestions(atlas, documents), [atlas, documents]);

    // Opens what a task links to: its ER table or field on the matching layer, otherwise its document
    // (or the document whose diagram draws the node), with the node outlined and anchored.
    const handleJumpToTask = useCallback(
        (task: TaskRecord) => {
            const node = task.linked_node?.trim() || null;
            const layer = node ? erLayerOf(atlas, node) : null;
            let docSlug =
                task.linked_doc_slug && documents.some((d) => d.slug === task.linked_doc_slug)
                    ? task.linked_doc_slug
                    : null;
            if (!docSlug && node && !layer) {
                docSlug =
                    documents.find(
                        (d) =>
                            d.format === 'markdown' &&
                            extractMermaidBlocks(d.body).some((block) => block.code.includes(node)),
                    )?.slug ?? null;
            }
            setActiveSimulationId(null);
            if (docSlug) {
                setActiveDocSlug(docSlug);
            }
            setStageTab(layer === 'data' ? 'data-er' : layer === 'system' ? 'system-er' : 'visual');
            setSelectedNode(node);
            setJumpTargets(node ? [node] : []);
            setJumpNonce((n) => n + 1);
            if (node) {
                setInspectorTab('comments');
            }
            if (isCompact) {
                setDrawerOpen(false);
            }
        },
        [atlas, documents, isCompact, setDrawerOpen],
    );

    // Diagrams render asynchronously, so wait for the outlined node before scrolling to it.
    useEffect(() => {
        if (jumpNonce === 0) {
            return;
        }
        let tries = 0;
        let timer = 0;
        const reveal = () => {
            const target = document.querySelector('[data-testid="pane-center"] [data-ai-highlighted="true"]');
            if (target) {
                target.scrollIntoView({ block: 'center', inline: 'center', behavior: 'smooth' });
                return;
            }
            if (++tries < 30) {
                timer = window.setTimeout(reveal, 100);
            }
        };
        timer = window.setTimeout(reveal, 50);
        return () => window.clearTimeout(timer);
    }, [jumpNonce]);

    async function handleSyncGit() {
        setSyncing(true);
        setSyncMessage(null);
        try {
            await apiJson<{ queued: boolean }>(`/projects/${project.slug}/sync`, { method: 'POST' });
            setSyncMessage('Git 同期ジョブをキューに投入しました。');
        } catch (err) {
            setSyncMessage(err instanceof Error ? err.message : 'Git 同期に失敗しました。');
        } finally {
            setSyncing(false);
        }
    }

    async function handleDiscardSimulation(sim: SimulationRecord) {
        try {
            await apiJson<void>(`/projects/${project.slug}/simulations/${sim.id}`, { method: 'DELETE' });
            setActiveSimulationId(null);
            router.reload({ only: ['simulations'] });
        } catch (err) {
            setSyncMessage(err instanceof Error ? err.message : 'シミュレーションの破棄に失敗しました。');
        }
    }

    const gridStyle: CSSProperties = isCompact
        ? ({ '--project-accent': project.accent_color || '#3b82f6' } as CSSProperties)
        : ({
              '--project-accent': project.accent_color || '#3b82f6',
              '--atlas-left-w': `${layout.leftWidth}px`,
              '--atlas-right-w': `${layout.rightWidth}px`,
          } as CSSProperties);

    const stageTabs: Array<{ key: StageTab; label: string }> = [
        { key: 'visual', label: 'ビジュアル / 文書' },
        { key: 'gallery', label: `図表一覧 (${allMermaidDiagrams.length})` },
        { key: 'data-er', label: `DB ER (${atlas.atlas.layers.data.entities.length})` },
        { key: 'system-er', label: `システム構成 (${atlas.atlas.layers.system.entities.length})` },
        { key: 'html-mocks', label: `HTML モック (${htmlDocs.length})` },
        { key: 'tasks', label: `タスク (Kanban) ${tasks.length}` },
    ];

    const activeHtmlMock = selectedHtmlMockSlug
        ? (htmlDocs.find((d) => d.slug === selectedHtmlMockSlug) ?? null)
        : null;

    return (
        <div
            data-testid="workspace-root"
            style={{ '--project-accent': project.accent_color || '#3b82f6' } as CSSProperties}
            className="flex h-screen flex-col overflow-hidden bg-[var(--ui-bg)] text-[var(--ui-fg)]"
        >
            <Head title={project.name} />

            <TopNav
                activeProject={project}
                projects={projects}
                rightSlot={
                    <div className="mr-1 flex items-center gap-1">
                        <button
                            type="button"
                            data-testid="toggle-follow-ai"
                            aria-pressed={followAI}
                            onClick={toggleFollowAI}
                            title="ON にすると AI の context_focus_highlight に連動して画面が自動切替します"
                            className={`rounded-md border px-2 py-1 text-xs font-semibold transition-colors duration-150 ${
                                followAI
                                    ? 'border-[var(--project-accent)] bg-[var(--project-accent)] text-white'
                                    : 'border-[var(--ui-border)] bg-transparent text-[var(--ui-muted-fg)] hover:bg-[var(--ui-secondary)] hover:text-[var(--ui-fg)]'
                            }`}
                        >
                            {followAI ? 'AI追従: ON' : 'AI追従'}
                        </button>
                        <button
                            type="button"
                            data-testid="toggle-left-pane"
                            aria-pressed={isCompact ? drawerOpen : !layout.leftCollapsed}
                            onClick={toggleLeft}
                            className="rounded-md border border-[var(--ui-border)] bg-transparent px-2 py-1 text-xs font-medium text-[var(--ui-muted-fg)] hover:bg-[var(--ui-secondary)] hover:text-[var(--ui-fg)]"
                        >
                            {isCompact ? (drawerOpen ? '索引を閉じる' : '索引メニュー') : '索引'}
                        </button>
                        <button
                            type="button"
                            data-testid="toggle-right-pane"
                            aria-pressed={!effectiveRightHidden}
                            onClick={toggleRight}
                            disabled={stageIsWide}
                            title={
                                stageIsWide
                                    ? 'HTML / タスクボード表示中は中央ステージを最大化するため右インスペクタを自動収納しています'
                                    : '右インスペクタ表示切替'
                            }
                            className="rounded-md border border-[var(--ui-border)] bg-transparent px-2 py-1 text-xs font-medium text-[var(--ui-muted-fg)] hover:bg-[var(--ui-secondary)] hover:text-[var(--ui-fg)] disabled:opacity-45"
                        >
                            詳細 / コメント
                        </button>
                        {can.syncGit && (
                            <button
                                type="button"
                                data-testid="sync-git-button"
                                disabled={!hasGitSync || syncing}
                                onClick={() => void handleSyncGit()}
                                title={
                                    hasGitSync
                                        ? 'Git エクスポートをキューに投入'
                                        : '管理画面 (/admin/projects) で Git 同期先が未設定です'
                                }
                                className="rounded-md border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-1 text-xs font-medium text-[var(--ui-fg)] hover:border-[var(--project-accent)] disabled:opacity-45"
                            >
                                {syncing ? '同期中...' : 'Git 同期'}
                            </button>
                        )}
                    </div>
                }
            />

            {activeHighlight && (
                <FollowAIBanner
                    highlight={activeHighlight}
                    followAI={followAI}
                    onJump={applyFocusHighlight}
                    onDismiss={dismissHighlight}
                />
            )}

            {syncMessage && (
                <div className="flex shrink-0 items-center justify-between border-b border-[var(--ui-border)] bg-[var(--ui-muted)] px-4 py-1.5 text-xs text-[var(--ui-fg)]">
                    <span>{syncMessage}</span>
                    <button
                        type="button"
                        onClick={() => setSyncMessage(null)}
                        className="text-[var(--ui-muted-fg)] hover:text-[var(--ui-fg)]"
                    >
                        閉じる
                    </button>
                </div>
            )}

            <div
                data-testid="workspace-grid"
                data-compact={isCompact ? 'true' : 'false'}
                data-left-hidden={effectiveLeftHidden ? 'true' : 'false'}
                data-right-hidden={effectiveRightHidden ? 'true' : 'false'}
                style={gridStyle}
                className="atlas-workspace-grid"
            >
                {/* Left Pane (inline on desktop, drawer when compact <= 1040px) */}
                {!isCompact && !layout.leftCollapsed && (
                    <LeftIndexPane
                        documents={documents}
                        simulations={simulations}
                        activeDocSlug={activeDocSlug}
                        activeSimulationId={activeSimulationId}
                        canEdit={can.editContent}
                        onSelectDoc={handleSelectDoc}
                        onSelectSimulation={handleSelectSimulation}
                        onCreateDoc={() => setDocModalState({ open: true, editing: null })}
                    />
                )}

                {isCompact && drawerOpen && (
                    <div
                        data-testid="compact-left-drawer"
                        className="border-b border-[var(--ui-border)] bg-[var(--ui-card)]"
                    >
                        <LeftIndexPane
                            documents={documents}
                            simulations={simulations}
                            activeDocSlug={activeDocSlug}
                            activeSimulationId={activeSimulationId}
                            canEdit={can.editContent}
                            onSelectDoc={handleSelectDoc}
                            onSelectSimulation={handleSelectSimulation}
                            onCreateDoc={() => setDocModalState({ open: true, editing: null })}
                        />
                    </div>
                )}

                {/* Left Splitter */}
                {!isCompact && !layout.leftCollapsed && (
                    <div
                        role="separator"
                        tabIndex={0}
                        aria-orientation="vertical"
                        aria-label="左パネル幅の調整"
                        data-testid="splitter-left"
                        data-dragging={draggingSide === 'left' ? 'true' : 'false'}
                        className="atlas-splitter"
                        onPointerDown={startLeftResize}
                        onDoubleClick={resetLeftWidth}
                        onKeyDown={(e) => {
                            if (e.key === 'ArrowLeft') {
                                e.preventDefault();
                                nudgeLeft(-16);
                            } else if (e.key === 'ArrowRight') {
                                e.preventDefault();
                                nudgeLeft(16);
                            }
                        }}
                    />
                )}

                {/* Center Stage */}
                <main
                    data-testid="pane-center"
                    className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-[var(--ui-bg)]"
                >
                    <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-[var(--ui-border)] bg-[var(--ui-card)] px-3.5 py-2">
                        <div
                            role="tablist"
                            aria-label="中央ステージ表示切替"
                            className="inline-flex max-w-full items-center gap-0.5 overflow-x-auto rounded-lg border border-[var(--ui-border)] bg-[var(--ui-muted)] p-0.5"
                        >
                            {stageTabs.map((tab) => {
                                const selected = stageTab === tab.key;
                                return (
                                    <button
                                        key={tab.key}
                                        type="button"
                                        role="tab"
                                        data-testid={`stage-tab-${tab.key}`}
                                        aria-selected={selected}
                                        onClick={() => setStageTab(tab.key)}
                                        className={`rounded-md px-2.5 py-1 text-xs font-medium whitespace-nowrap transition-colors duration-150 ${
                                            selected
                                                ? 'bg-[var(--ui-card)] font-semibold text-[var(--ui-fg)] shadow-xs'
                                                : 'text-[var(--ui-muted-fg)] hover:text-[var(--ui-fg)]'
                                        }`}
                                    >
                                        {tab.label}
                                    </button>
                                );
                            })}
                        </div>

                        {stageTab === 'visual' && activeDoc && !activeSim && can.editContent && (
                            <button
                                type="button"
                                data-testid="edit-doc-button"
                                onClick={() => setDocModalState({ open: true, editing: activeDoc })}
                                className={secondaryButton}
                            >
                                編集
                            </button>
                        )}
                    </div>

                    <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
                        {/* Tab 1: Visual / Document or Simulation */}
                        {stageTab === 'visual' && (
                            <>
                                {activeSim ? (
                                    <div className="flex flex-1 flex-col gap-4" data-testid="simulation-stage">
                                        <div
                                            data-testid="simulation-banner"
                                            className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-[var(--ui-warning)]/60 bg-[var(--ui-warning-surface)] px-4 py-3"
                                        >
                                            <div>
                                                <div className="text-sm font-bold text-[var(--ui-warning)]">
                                                    未確定・一時シミュレーション（自動失効:{' '}
                                                    <span className="tabular-nums">
                                                        {new Date(activeSim.expires_at).toLocaleString()}
                                                    </span>
                                                    ）
                                                </div>
                                                <p className="mt-0.5 text-xs text-[var(--ui-fg)]">
                                                    この案は正式ドキュメントや ER グラフ・Git 同期には含まれません。
                                                </p>
                                            </div>
                                            <div className="flex flex-wrap gap-2">
                                                {can.promoteSimulation && (
                                                    <button
                                                        type="button"
                                                        data-testid="open-promote-modal"
                                                        onClick={() => setPromoteModalSim(activeSim)}
                                                        className={primaryButton}
                                                    >
                                                        意思決定して正式ドキュメントへ昇格
                                                    </button>
                                                )}
                                                {can.editContent && (
                                                    <button
                                                        type="button"
                                                        onClick={() => void handleDiscardSimulation(activeSim)}
                                                        className={dangerButton}
                                                    >
                                                        破棄
                                                    </button>
                                                )}
                                            </div>
                                        </div>

                                        <div>
                                            <h1 className="text-lg font-bold tracking-tight text-[var(--ui-fg)]">
                                                {activeSim.title}
                                            </h1>
                                            {activeSim.summary && (
                                                <p className="mt-1 text-sm text-[var(--ui-muted-fg)]">
                                                    {activeSim.summary}
                                                </p>
                                            )}
                                            <div className="mt-2 text-xs tabular-nums text-[var(--ui-muted-fg)]">
                                                提案者: {activeSim.created_by_name} ・ 作成:{' '}
                                                {new Date(activeSim.created_at).toLocaleString()}
                                            </div>
                                        </div>

                                        {activeSim.format === 'html' ? (
                                            <HtmlSandboxFrame
                                                src={`/projects/${project.slug}/simulations/${activeSim.id}/raw-html`}
                                                title={activeSim.title}
                                                isSimulation
                                                dragging={draggingSide !== null}
                                            />
                                        ) : (
                                            <MarkdownStage body={activeSim.body} onSelectDoc={handleSelectDoc} />
                                        )}
                                    </div>
                                ) : activeDoc ? (
                                    <div className="flex flex-1 flex-col gap-4" data-testid="document-stage">
                                        <div className="border-b border-[var(--ui-border)] pb-3">
                                            <h1
                                                data-testid="active-doc-title"
                                                className="text-lg font-bold tracking-tight text-[var(--ui-fg)]"
                                            >
                                                {activeDoc.title}
                                            </h1>
                                            {activeDoc.summary && (
                                                <p className="mt-1 max-w-[68ch] text-sm text-[var(--ui-muted-fg)]">
                                                    {activeDoc.summary}
                                                </p>
                                            )}
                                            <div
                                                data-testid="doc-attribution-meta"
                                                className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs tabular-nums text-[var(--ui-muted-fg)]"
                                            >
                                                <span>作成: {activeDoc.created_by_name}</span>
                                                <span>({new Date(activeDoc.created_at).toLocaleString()})</span>
                                                <span>更新: {activeDoc.updated_by_name}</span>
                                                <span>({new Date(activeDoc.updated_at).toLocaleString()})</span>
                                                <span className="font-mono">{activeDoc.category}</span>
                                                <span className="font-mono">{activeDoc.status}</span>
                                            </div>
                                            {(activeDoc.evidence ?? []).length > 0 && (
                                                <div
                                                    data-testid="doc-evidence-badges"
                                                    className="mt-2 flex flex-wrap items-center gap-1.5"
                                                >
                                                    <span className="text-[11px] font-semibold text-[var(--ui-muted-fg)]">
                                                        根拠:
                                                    </span>
                                                    {(activeDoc.evidence ?? []).map((ev, i) => (
                                                        <span
                                                            key={i}
                                                            className="rounded border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-0.5 font-mono text-[11px] text-[var(--ui-fg)]"
                                                        >
                                                            {ev}
                                                        </span>
                                                    ))}
                                                </div>
                                            )}
                                        </div>

                                        {activeDoc.format === 'html' ? (
                                            <HtmlSandboxFrame
                                                src={`/projects/${project.slug}/docs/${activeDoc.slug}/raw-html`}
                                                title={activeDoc.title}
                                                dragging={draggingSide !== null}
                                            />
                                        ) : (
                                            <MarkdownStage
                                                body={activeDoc.body}
                                                selectedNode={selectedNode}
                                                highlightedTargets={highlightedTargets}
                                                onSelectNode={handleSelectAnchor}
                                                onSelectDoc={handleSelectDoc}
                                                onOpenErLayer={(layer) =>
                                                    setStageTab(layer === 'data' ? 'data-er' : 'system-er')
                                                }
                                            />
                                        )}
                                    </div>
                                ) : (
                                    <div className="rounded-lg border border-dashed border-[var(--ui-border)] bg-[var(--ui-card)] p-8 text-center">
                                        <p className="text-sm font-medium text-[var(--ui-fg)]">
                                            このプロジェクトにはまだ正式ドキュメントがありません。
                                        </p>
                                        <p className="mt-1 text-xs text-[var(--ui-muted-fg)]">
                                            ユースケース図・状態遷移図・ER 定義・HTML
                                            モックを作成するか、左ペインの一時シミュレーションを確認してください。
                                        </p>
                                        {can.editContent && (
                                            <button
                                                type="button"
                                                onClick={() => setDocModalState({ open: true, editing: null })}
                                                className={`${primaryButton} mt-4`}
                                            >
                                                最初のドキュメントを作成
                                            </button>
                                        )}
                                    </div>
                                )}
                            </>
                        )}

                        {/* Tab 2: Diagram Gallery */}
                        {stageTab === 'gallery' && (
                            <div data-testid="diagram-gallery" className="flex flex-col gap-3">
                                {allMermaidDiagrams.length === 0 ? (
                                    <div className="rounded-lg border border-dashed border-[var(--ui-border)] bg-[var(--ui-card)] p-8 text-center text-sm text-[var(--ui-muted-fg)]">
                                        プロジェクト内に Mermaid 図表はまだありません。
                                    </div>
                                ) : (
                                    <div className="grid gap-4 lg:grid-cols-2">
                                        {allMermaidDiagrams.map((item) => (
                                            <div
                                                key={`${item.doc.slug}-${item.index}`}
                                                className="flex flex-col gap-2 rounded-lg border border-[var(--ui-border)] bg-[var(--ui-card)] p-3"
                                            >
                                                <div className="flex items-center justify-between gap-2">
                                                    <div className="min-w-0">
                                                        <div className="truncate text-sm font-semibold text-[var(--ui-fg)]">
                                                            {item.doc.title}
                                                        </div>
                                                        <div className="truncate font-mono text-xs text-[var(--ui-muted-fg)]">
                                                            {item.doc.slug} · {item.label}
                                                        </div>
                                                    </div>
                                                    <button
                                                        type="button"
                                                        onClick={() => handleSelectDoc(item.doc.slug)}
                                                        className={secondaryButton}
                                                    >
                                                        開く →
                                                    </button>
                                                </div>
                                                <MermaidDiagram code={item.code} title={item.label} compact />
                                            </div>
                                        ))}
                                    </div>
                                )}
                            </div>
                        )}

                        {/* Tab 3: DB ER (layers.data) */}
                        {stageTab === 'data-er' && (
                            <ErCanvas
                                layer="data"
                                graph={atlas.atlas.layers.data}
                                allEdges={atlas.atlas.edges ?? []}
                                highlightedTargets={highlightedTargets}
                                onSelectDoc={handleSelectDoc}
                                onSelectAnchor={handleSelectAnchor}
                                onSwitchLayer={(l) => setStageTab(l === 'data' ? 'data-er' : 'system-er')}
                            />
                        )}

                        {/* Tab 4: System Architecture (layers.system) */}
                        {stageTab === 'system-er' && (
                            <ErCanvas
                                layer="system"
                                graph={atlas.atlas.layers.system}
                                allEdges={atlas.atlas.edges ?? []}
                                highlightedTargets={highlightedTargets}
                                onSelectDoc={handleSelectDoc}
                                onSelectAnchor={handleSelectAnchor}
                                onSwitchLayer={(l) => setStageTab(l === 'data' ? 'data-er' : 'system-er')}
                            />
                        )}

                        {/* Tab 6: Kanban task board */}
                        {stageTab === 'tasks' && (
                            <KanbanBoard
                                project={project}
                                tasks={tasks}
                                members={members}
                                documents={documents}
                                nodeSuggestions={taskNodeSuggestions}
                                canEdit={can.editContent}
                                canConfigureGitHub={can.configureGitHub}
                                canSyncGitHub={can.syncGitHub}
                                highlightedTargets={highlightedTargets}
                                onJump={handleJumpToTask}
                            />
                        )}

                        {/* Tab 5: HTML Mocks */}
                        {stageTab === 'html-mocks' && (
                            <div data-testid="html-mocks-stage" className="flex flex-1 flex-col gap-3">
                                {htmlDocs.length === 0 ? (
                                    <div className="rounded-lg border border-dashed border-[var(--ui-border)] bg-[var(--ui-card)] p-8 text-center text-sm text-[var(--ui-muted-fg)]">
                                        HTML 形式のモックドキュメントはまだありません。
                                    </div>
                                ) : (
                                    <>
                                        <div className="flex flex-wrap gap-1.5">
                                            {htmlDocs.map((doc) => {
                                                const selected = doc.slug === activeHtmlMock?.slug;
                                                return (
                                                    <button
                                                        key={doc.id}
                                                        type="button"
                                                        onClick={() => setSelectedHtmlMockSlug(doc.slug)}
                                                        className={`rounded-md border px-3 py-1.5 text-xs font-medium ${
                                                            selected
                                                                ? 'border-[var(--project-accent)] bg-[var(--ui-card)] text-[var(--ui-fg)]'
                                                                : 'border-[var(--ui-border)] bg-[var(--ui-bg)] text-[var(--ui-muted-fg)] hover:text-[var(--ui-fg)]'
                                                        }`}
                                                    >
                                                        {doc.title}
                                                    </button>
                                                );
                                            })}
                                        </div>
                                        {activeHtmlMock && (
                                            <HtmlSandboxFrame
                                                src={`/projects/${project.slug}/docs/${activeHtmlMock.slug}/raw-html`}
                                                title={activeHtmlMock.title}
                                                dragging={draggingSide !== null}
                                            />
                                        )}
                                    </>
                                )}
                            </div>
                        )}
                    </div>
                </main>

                {/* Right Splitter */}
                {!isCompact && !effectiveRightHidden && (
                    <div
                        role="separator"
                        tabIndex={0}
                        aria-orientation="vertical"
                        aria-label="右パネル幅の調整"
                        data-testid="splitter-right"
                        data-dragging={draggingSide === 'right' ? 'true' : 'false'}
                        className="atlas-splitter"
                        onPointerDown={startRightResize}
                        onDoubleClick={resetRightWidth}
                        onKeyDown={(e) => {
                            if (e.key === 'ArrowLeft') {
                                e.preventDefault();
                                nudgeRight(16);
                            } else if (e.key === 'ArrowRight') {
                                e.preventDefault();
                                nudgeRight(-16);
                            }
                        }}
                    />
                )}

                {/* Right Inspector (always mounted, toggled with hidden attribute so state & rightCollapsed stay intact) */}
                <RightInspector
                    projectSlug={project.slug}
                    activeDoc={activeSim ? null : activeDoc}
                    atlas={atlas}
                    currentUserId={auth.user?.id ?? null}
                    canModerateComments={can.editContent}
                    selectedNode={selectedNode}
                    onClearSelectedNode={() => setSelectedNode(null)}
                    activeTab={inspectorTab}
                    onTabChange={setInspectorTab}
                    onSelectDoc={handleSelectDoc}
                    hidden={effectiveRightHidden}
                />
            </div>

            {docModalState.open && (
                <DocumentModal
                    projectSlug={project.slug}
                    editingDoc={docModalState.editing}
                    onClose={() => setDocModalState({ open: false, editing: null })}
                    onSaved={(savedDoc) => {
                        setDocModalState({ open: false, editing: null });
                        setActiveSimulationId(null);
                        pendingDocSlugRef.current = savedDoc.slug;
                        setActiveDocSlug(savedDoc.slug);
                        setStageTab('visual');
                        router.reload({
                            only: ['documents', 'atlas'],
                            onSuccess: () => {
                                pendingDocSlugRef.current = null;
                                setActiveDocSlug(savedDoc.slug);
                            },
                            onError: () => {
                                pendingDocSlugRef.current = null;
                            },
                        });
                    }}
                    onDeleted={() => {
                        setDocModalState({ open: false, editing: null });
                        pendingDocSlugRef.current = null;
                        setActiveDocSlug(null);
                        router.reload({ only: ['documents', 'atlas'] });
                    }}
                />
            )}

            {promoteModalSim && (
                <PromoteSimulationModal
                    projectSlug={project.slug}
                    simulation={promoteModalSim}
                    documents={documents}
                    onClose={() => setPromoteModalSim(null)}
                    onPromoted={(doc) => {
                        setPromoteModalSim(null);
                        setActiveSimulationId(null);
                        pendingDocSlugRef.current = doc.slug;
                        setActiveDocSlug(doc.slug);
                        setStageTab('visual');
                        router.reload({
                            only: ['documents', 'atlas', 'simulations'],
                            onSuccess: () => {
                                pendingDocSlugRef.current = null;
                                setActiveDocSlug(doc.slug);
                            },
                            onError: () => {
                                pendingDocSlugRef.current = null;
                            },
                        });
                    }}
                />
            )}
        </div>
    );
}
