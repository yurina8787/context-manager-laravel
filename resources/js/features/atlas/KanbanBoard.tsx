import { router } from '@inertiajs/react';
import { type DragEvent, useEffect, useMemo, useState } from 'react';

import { inputClass, primaryButton, secondaryButton } from '../../components/ui';
import { apiJson } from '../../lib/api';
import type { DocumentRecord, Project, ProjectMember, TaskRecord, TaskSource, TaskStatus } from '../../types';
import TaskModal from './TaskModal';
import { TASK_COLUMNS, safeExternalUrl } from './taskLinks';

interface KanbanBoardProps {
    project: Project;
    tasks: TaskRecord[];
    members: ProjectMember[];
    documents: DocumentRecord[];
    nodeSuggestions: string[];
    canEdit: boolean;
    canConfigureGitHub: boolean;
    canSyncGitHub: boolean;
    highlightedTargets: string[];
    onJump: (task: TaskRecord) => void;
}

type SourceFilter = 'all' | TaskSource;
type StatusFilter = 'all' | TaskStatus;
/** Where a dragged card would land: before beforeId, or at the end of the column when null. */
type DropTarget = { status: TaskStatus; beforeId: number | null };

const SOURCE_OPTIONS: Array<{ value: SourceFilter; label: string }> = [
    { value: 'all', label: 'すべての種別' },
    { value: 'manual', label: 'Manual' },
    { value: 'github_issue', label: 'GitHub Issue' },
    { value: 'github_pr', label: 'GitHub PR' },
];

const byPosition = (a: TaskRecord, b: TaskRecord) => a.position - b.position || a.id - b.id;

function columnOf(board: TaskRecord[], status: TaskStatus, exceptId?: number): TaskRecord[] {
    return board.filter((t) => t.status === status && t.id !== exceptId).sort(byPosition);
}

/** The board after moving a task, with every touched column renumbered 0..n-1 as the server does. */
function applyMove(board: TaskRecord[], taskId: number, status: TaskStatus, position: number): TaskRecord[] {
    const moving = board.find((t) => t.id === taskId);
    if (!moving) {
        return board;
    }
    const dest = columnOf(board, status, taskId);
    dest.splice(Math.min(Math.max(position, 0), dest.length), 0, { ...moving, status });
    const changed = new Map<number, TaskRecord>();
    dest.forEach((t, i) => changed.set(t.id, { ...t, position: i }));
    if (moving.status !== status) {
        columnOf(board, moving.status, taskId).forEach((t, i) => changed.set(t.id, { ...t, position: i }));
    }
    return board.map((t) => changed.get(t.id) ?? t);
}

function sourceLabel(task: TaskRecord): string {
    if (task.source === 'github_issue') {
        return `Issue #${task.external_number ?? '?'}`;
    }
    if (task.source === 'github_pr') {
        return `PR #${task.external_number ?? '?'}`;
    }
    return 'Manual';
}

function isTargeted(task: TaskRecord, targets: string[]): boolean {
    return targets.some((raw) => {
        const t = raw.trim().toLowerCase();
        return (
            t === `#${task.id}` ||
            t === `task:${task.id}` ||
            (task.external_number !== null && t === `#${task.external_number}`) ||
            t === task.title.toLowerCase()
        );
    });
}

export default function KanbanBoard({
    project,
    tasks,
    members,
    documents,
    nodeSuggestions,
    canEdit,
    canConfigureGitHub,
    canSyncGitHub,
    highlightedTargets,
    onJump,
}: KanbanBoardProps) {
    const [board, setBoard] = useState<TaskRecord[]>(tasks);
    const [assigneeFilter, setAssigneeFilter] = useState('all');
    const [sourceFilter, setSourceFilter] = useState<SourceFilter>('all');
    const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
    const [query, setQuery] = useState('');
    const [dragId, setDragId] = useState<number | null>(null);
    const [dropTarget, setDropTarget] = useState<DropTarget | null>(null);
    const [modal, setModal] = useState<{ editing: TaskRecord | null; status: TaskStatus } | null>(null);
    const [message, setMessage] = useState<string | null>(null);
    const [repoInput, setRepoInput] = useState(project.github_repo ?? '');
    const [savingRepo, setSavingRepo] = useState(false);
    const [syncing, setSyncing] = useState(false);

    useEffect(() => setBoard(tasks), [tasks]);
    useEffect(() => setRepoInput(project.github_repo ?? ''), [project.github_repo]);

    const visible = useMemo(() => {
        const q = query.trim().toLowerCase();
        return (task: TaskRecord) =>
            (assigneeFilter === 'all' ||
                (assigneeFilter === 'none'
                    ? task.assignee_user_id === null
                    : String(task.assignee_user_id) === assigneeFilter)) &&
            (sourceFilter === 'all' || task.source === sourceFilter) &&
            (!q ||
                task.title.toLowerCase().includes(q) ||
                task.description.toLowerCase().includes(q) ||
                (task.linked_node ?? '').toLowerCase().includes(q) ||
                (task.external_number !== null && `#${task.external_number}` === q));
    }, [assigneeFilter, sourceFilter, query]);

    const columns = TASK_COLUMNS.filter((c) => statusFilter === 'all' || c.status === statusFilter).map((col) => {
        const all = columnOf(board, col.status);
        return { ...col, all, cards: all.filter(visible) };
    });

    async function move(task: TaskRecord, status: TaskStatus, position: number) {
        const current = columnOf(board, task.status).findIndex((t) => t.id === task.id);
        if (status === task.status && position === current) {
            return;
        }
        const before = board;
        setBoard(applyMove(board, task.id, status, position));
        setMessage(null);
        try {
            const res = await apiJson<{ tasks: TaskRecord[] }>(`/projects/${project.slug}/tasks/${task.id}/position`, {
                method: 'PATCH',
                body: { status, position },
            });
            setBoard(res.tasks);
        } catch (err) {
            setBoard(before);
            setMessage(err instanceof Error ? err.message : 'タスクの移動に失敗しました。');
        }
    }

    function dropAt(status: TaskStatus, beforeId: number | null) {
        const task = board.find((t) => t.id === dragId);
        setDragId(null);
        setDropTarget(null);
        if (!task) {
            return;
        }
        const dest = columnOf(board, status, task.id);
        if (beforeId === task.id) {
            // Dropped just above itself: it stays where it is.
            return;
        }
        const index = beforeId === null ? -1 : dest.findIndex((t) => t.id === beforeId);
        void move(task, status, index === -1 ? dest.length : index);
    }

    function quickMove(task: TaskRecord, delta: { column?: number; row?: number }) {
        if (delta.column) {
            const at = TASK_COLUMNS.findIndex((c) => c.status === task.status) + delta.column;
            const next = TASK_COLUMNS[at];
            if (next) {
                void move(task, next.status, columnOf(board, next.status).length);
            }
            return;
        }
        const index = columnOf(board, task.status).findIndex((t) => t.id === task.id);
        const target = index + (delta.row ?? 0);
        if (target >= 0 && target < columnOf(board, task.status).length) {
            void move(task, task.status, target);
        }
    }

    function onCardDragOver(e: DragEvent<HTMLElement>, status: TaskStatus, cards: TaskRecord[], index: number) {
        if (dragId === null) {
            return;
        }
        e.preventDefault();
        e.stopPropagation();
        e.dataTransfer.dropEffect = 'move';
        const rect = e.currentTarget.getBoundingClientRect();
        const before = e.clientY < rect.top + rect.height / 2 ? cards[index] : cards[index + 1];
        const beforeId = before?.id ?? null;
        if (dropTarget?.status !== status || dropTarget.beforeId !== beforeId) {
            setDropTarget({ status, beforeId });
        }
    }

    async function saveRepo(e: React.FormEvent) {
        e.preventDefault();
        setSavingRepo(true);
        setMessage(null);
        try {
            await apiJson(`/projects/${project.slug}/github-config`, {
                method: 'PATCH',
                body: { github_repo: repoInput.trim() },
            });
            setMessage(
                repoInput.trim()
                    ? `GitHub リポジトリを ${repoInput.trim()} に設定しました。`
                    : 'GitHub 連携を解除しました。',
            );
            router.reload({ only: ['project'] });
        } catch (err) {
            setMessage(err instanceof Error ? err.message : 'GitHub リポジトリの保存に失敗しました。');
        } finally {
            setSavingRepo(false);
        }
    }

    async function syncGitHub() {
        setSyncing(true);
        setMessage(null);
        try {
            await apiJson(`/projects/${project.slug}/github-sync`, { method: 'POST' });
            setMessage('GitHub の Issue / PR 同期をキューに投入しました。完了後に再読込すると反映されます。');
            router.reload({ only: ['tasks'] });
        } catch (err) {
            setMessage(err instanceof Error ? err.message : 'GitHub 同期に失敗しました。');
        } finally {
            setSyncing(false);
        }
    }

    const filtering =
        assigneeFilter !== 'all' || sourceFilter !== 'all' || statusFilter !== 'all' || query.trim() !== '';
    const selectClass = `${inputClass} !w-auto !py-1 text-xs`;

    return (
        <div data-testid="kanban-board" className="flex min-h-0 flex-1 flex-col gap-3">
            <div
                data-testid="github-sync-bar"
                className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--ui-border)] bg-[var(--ui-card)] px-3 py-2"
            >
                <div className="flex min-w-0 flex-wrap items-center gap-2 text-xs">
                    <span className="font-semibold text-[var(--ui-fg)]">GitHub 連携</span>
                    {project.github_repo ? (
                        <a
                            data-testid="github-repo-link"
                            href={`https://github.com/${project.github_repo}`}
                            target="_blank"
                            rel="noreferrer noopener"
                            className="font-mono text-[var(--project-accent)] hover:underline"
                        >
                            {project.github_repo}
                        </a>
                    ) : (
                        <span className="text-[var(--ui-muted-fg)]">未設定</span>
                    )}
                </div>
                <div className="flex flex-wrap items-center gap-2">
                    {canConfigureGitHub && (
                        <form onSubmit={(e) => void saveRepo(e)} className="flex items-center gap-1.5">
                            <label htmlFor="github-repo" className="sr-only">
                                GitHub リポジトリ (owner/repo)
                            </label>
                            <input
                                id="github-repo"
                                data-testid="github-repo-input"
                                value={repoInput}
                                onChange={(e) => setRepoInput(e.target.value)}
                                placeholder="owner/repo"
                                maxLength={200}
                                className={`${inputClass} !w-48 !py-1 font-mono text-xs`}
                            />
                            <button
                                type="submit"
                                data-testid="github-repo-save"
                                disabled={savingRepo}
                                className={secondaryButton}
                            >
                                {savingRepo ? '保存中...' : '保存'}
                            </button>
                        </form>
                    )}
                    {canSyncGitHub && project.github_repo && (
                        <button
                            type="button"
                            data-testid="github-sync-button"
                            disabled={syncing}
                            onClick={() => void syncGitHub()}
                            className={secondaryButton}
                        >
                            {syncing ? '同期中...' : 'GitHub 同期'}
                        </button>
                    )}
                    {canEdit && (
                        <button
                            type="button"
                            data-testid="kanban-new-task"
                            onClick={() => setModal({ editing: null, status: 'todo' })}
                            className={primaryButton}
                        >
                            + タスク
                        </button>
                    )}
                </div>
            </div>

            <div className="flex flex-wrap items-center gap-2" role="search" aria-label="タスクの絞り込み">
                <input
                    data-testid="kanban-filter-search"
                    type="search"
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    placeholder="タイトル・説明・ノード・#番号で検索"
                    aria-label="タスク検索"
                    className={`${inputClass} !w-60 !py-1 text-xs`}
                />
                <select
                    data-testid="kanban-filter-assignee"
                    aria-label="担当者で絞り込み"
                    value={assigneeFilter}
                    onChange={(e) => setAssigneeFilter(e.target.value)}
                    className={selectClass}
                >
                    <option value="all">すべての担当者</option>
                    <option value="none">未割り当て</option>
                    {members.map((m) => (
                        <option key={m.user_id} value={String(m.user_id)}>
                            {m.name}
                        </option>
                    ))}
                </select>
                <select
                    data-testid="kanban-filter-source"
                    aria-label="種別で絞り込み"
                    value={sourceFilter}
                    onChange={(e) => setSourceFilter(e.target.value as SourceFilter)}
                    className={selectClass}
                >
                    {SOURCE_OPTIONS.map((o) => (
                        <option key={o.value} value={o.value}>
                            {o.label}
                        </option>
                    ))}
                </select>
                <select
                    data-testid="kanban-filter-status"
                    aria-label="ステータスで絞り込み"
                    value={statusFilter}
                    onChange={(e) => setStatusFilter(e.target.value as StatusFilter)}
                    className={selectClass}
                >
                    <option value="all">すべてのステータス</option>
                    {TASK_COLUMNS.map((c) => (
                        <option key={c.status} value={c.status}>
                            {c.label}
                        </option>
                    ))}
                </select>
                {filtering && (
                    <button
                        type="button"
                        onClick={() => {
                            setAssigneeFilter('all');
                            setSourceFilter('all');
                            setStatusFilter('all');
                            setQuery('');
                        }}
                        className="text-xs text-[var(--ui-muted-fg)] underline hover:text-[var(--ui-fg)]"
                    >
                        絞り込みを解除
                    </button>
                )}
            </div>

            {message && (
                <div
                    role="status"
                    data-testid="kanban-message"
                    className="flex items-center justify-between rounded-md border border-[var(--ui-border)] bg-[var(--ui-muted)] px-3 py-1.5 text-xs text-[var(--ui-fg)]"
                >
                    <span>{message}</span>
                    <button
                        type="button"
                        onClick={() => setMessage(null)}
                        className="text-[var(--ui-muted-fg)] hover:text-[var(--ui-fg)]"
                    >
                        閉じる
                    </button>
                </div>
            )}

            <div className="flex min-h-0 flex-1 gap-3 overflow-x-auto pb-2">
                {columns.map((col) => {
                    const showEndIndicator = dropTarget?.status === col.status && dropTarget.beforeId === null;
                    return (
                        <section
                            key={col.status}
                            data-testid={`kanban-col-${col.status}`}
                            aria-label={`${col.label} 列`}
                            data-drop-active={dropTarget?.status === col.status ? 'true' : 'false'}
                            onDragOver={(e) => {
                                if (dragId === null) {
                                    return;
                                }
                                e.preventDefault();
                                e.dataTransfer.dropEffect = 'move';
                                if (dropTarget?.status !== col.status || dropTarget.beforeId !== null) {
                                    setDropTarget({ status: col.status, beforeId: null });
                                }
                            }}
                            onDragLeave={(e) => {
                                if (!e.currentTarget.contains(e.relatedTarget as Node | null)) {
                                    setDropTarget((t) => (t?.status === col.status ? null : t));
                                }
                            }}
                            onDrop={(e) => {
                                e.preventDefault();
                                dropAt(col.status, dropTarget?.status === col.status ? dropTarget.beforeId : null);
                            }}
                            className={`flex w-64 min-w-[15rem] shrink-0 flex-col rounded-lg border bg-[var(--ui-muted)] transition-colors duration-150 ${
                                dropTarget?.status === col.status
                                    ? 'border-[var(--project-accent)]'
                                    : 'border-[var(--ui-border)]'
                            }`}
                        >
                            <header className="flex items-center justify-between gap-2 border-b border-[var(--ui-border)] px-3 py-2">
                                <h3 className="text-xs font-bold tracking-wide text-[var(--ui-fg)] uppercase">
                                    {col.label}
                                </h3>
                                <span
                                    data-testid={`kanban-col-count-${col.status}`}
                                    className="rounded-full bg-[var(--ui-card)] px-2 py-0.5 text-[11px] font-semibold tabular-nums text-[var(--ui-muted-fg)]"
                                >
                                    {col.cards.length}
                                </span>
                            </header>
                            <ol className="flex min-h-24 flex-1 flex-col gap-2 overflow-y-auto p-2">
                                {col.cards.map((task, index) => {
                                    const url = safeExternalUrl(task.external_url);
                                    const highlighted = isTargeted(task, highlightedTargets);
                                    const columnIndex = TASK_COLUMNS.findIndex((c) => c.status === task.status);
                                    const row = col.all.findIndex((t) => t.id === task.id);
                                    const showIndicator =
                                        dropTarget?.status === col.status && dropTarget.beforeId === task.id;
                                    return (
                                        <li key={task.id} className="flex flex-col gap-2">
                                            {showIndicator && (
                                                <div
                                                    data-testid="kanban-drop-indicator"
                                                    className="h-1 rounded-full bg-[var(--project-accent)]"
                                                />
                                            )}
                                            <article
                                                data-testid={`task-card-${task.id}`}
                                                data-task-status={task.status}
                                                data-ai-highlighted={highlighted ? 'true' : 'false'}
                                                draggable={canEdit}
                                                aria-grabbed={dragId === task.id}
                                                onDragStart={(e) => {
                                                    e.dataTransfer.effectAllowed = 'move';
                                                    e.dataTransfer.setData('text/plain', String(task.id));
                                                    setDragId(task.id);
                                                }}
                                                onDragEnd={() => {
                                                    setDragId(null);
                                                    setDropTarget(null);
                                                }}
                                                onDragOver={(e) => onCardDragOver(e, col.status, col.cards, index)}
                                                onDrop={(e) => {
                                                    e.preventDefault();
                                                    e.stopPropagation();
                                                    dropAt(
                                                        col.status,
                                                        dropTarget?.status === col.status
                                                            ? dropTarget.beforeId
                                                            : task.id,
                                                    );
                                                }}
                                                className={`flex flex-col gap-1.5 rounded-md border bg-[var(--ui-card)] p-2.5 shadow-xs ${
                                                    canEdit ? 'cursor-grab active:cursor-grabbing' : ''
                                                } ${dragId === task.id ? 'opacity-50' : ''} ${
                                                    highlighted
                                                        ? 'border-[var(--project-accent)] ring-2 ring-[var(--project-accent)]'
                                                        : 'border-[var(--ui-border)]'
                                                }`}
                                            >
                                                <div className="flex items-center justify-between gap-2">
                                                    {url ? (
                                                        <a
                                                            data-testid={`task-source-${task.id}`}
                                                            href={url}
                                                            target="_blank"
                                                            rel="noreferrer noopener"
                                                            className="rounded bg-[var(--ui-secondary)] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[var(--project-accent)] hover:underline"
                                                        >
                                                            {sourceLabel(task)}
                                                        </a>
                                                    ) : (
                                                        <span
                                                            data-testid={`task-source-${task.id}`}
                                                            className="rounded bg-[var(--ui-secondary)] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[var(--ui-muted-fg)]"
                                                        >
                                                            {sourceLabel(task)}
                                                        </span>
                                                    )}
                                                    {task.assignee_name && (
                                                        <span
                                                            data-testid={`task-assignee-${task.id}`}
                                                            className="truncate rounded-full border border-[var(--ui-border)] px-1.5 py-0.5 text-[10px] text-[var(--ui-fg)]"
                                                            title="担当者"
                                                        >
                                                            {task.assignee_name}
                                                        </span>
                                                    )}
                                                </div>

                                                {canEdit ? (
                                                    <button
                                                        type="button"
                                                        data-testid={`task-edit-${task.id}`}
                                                        onClick={() => setModal({ editing: task, status: task.status })}
                                                        className="text-left text-sm font-semibold break-words text-[var(--ui-fg)] hover:underline"
                                                    >
                                                        {task.title}
                                                    </button>
                                                ) : (
                                                    <div className="text-sm font-semibold break-words text-[var(--ui-fg)]">
                                                        {task.title}
                                                    </div>
                                                )}
                                                {task.description && (
                                                    <p className="line-clamp-2 text-xs whitespace-pre-line text-[var(--ui-muted-fg)]">
                                                        {task.description}
                                                    </p>
                                                )}

                                                {(task.linked_doc_title || task.linked_node) && (
                                                    <div className="flex flex-wrap items-center gap-1">
                                                        {task.linked_doc_title && (
                                                            <span className="truncate rounded border border-[var(--ui-border)] bg-[var(--ui-bg)] px-1.5 py-0.5 text-[10px] text-[var(--ui-fg)]">
                                                                文書: {task.linked_doc_title}
                                                            </span>
                                                        )}
                                                        {task.linked_node && (
                                                            <span className="truncate rounded border border-[var(--project-accent)]/40 bg-[var(--ui-bg)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--project-accent)]">
                                                                {task.linked_node}
                                                            </span>
                                                        )}
                                                        <button
                                                            type="button"
                                                            data-testid={`task-jump-${task.id}`}
                                                            onClick={() => onJump(task)}
                                                            className="ml-auto rounded border border-[var(--project-accent)] px-1.5 py-0.5 text-[10px] font-semibold text-[var(--project-accent)] hover:bg-[var(--project-accent)] hover:text-white"
                                                        >
                                                            ジャンプ →
                                                        </button>
                                                    </div>
                                                )}

                                                <div className="text-[10px] text-[var(--ui-muted-fg)]">
                                                    作成: {task.created_by_name}
                                                    {task.updated_by_name !== task.created_by_name &&
                                                        ` ・ 更新: ${task.updated_by_name}`}
                                                </div>

                                                {canEdit && (
                                                    <div
                                                        className="flex items-center gap-1"
                                                        role="group"
                                                        aria-label={`「${task.title}」を移動`}
                                                    >
                                                        {(
                                                            [
                                                                [
                                                                    'left',
                                                                    '←',
                                                                    '前の列へ',
                                                                    { column: -1 },
                                                                    columnIndex > 0,
                                                                ],
                                                                ['up', '↑', '上へ', { row: -1 }, row > 0],
                                                                [
                                                                    'down',
                                                                    '↓',
                                                                    '下へ',
                                                                    { row: 1 },
                                                                    row < col.all.length - 1,
                                                                ],
                                                                [
                                                                    'right',
                                                                    '→',
                                                                    '次の列へ',
                                                                    { column: 1 },
                                                                    columnIndex < TASK_COLUMNS.length - 1,
                                                                ],
                                                            ] as const
                                                        ).map(([key, glyph, label, delta, enabled]) => (
                                                            <button
                                                                key={key}
                                                                type="button"
                                                                data-testid={`task-move-${key}-${task.id}`}
                                                                aria-label={label}
                                                                title={label}
                                                                disabled={!enabled}
                                                                onClick={() => quickMove(task, delta)}
                                                                className="rounded border border-[var(--ui-border)] px-1.5 text-xs text-[var(--ui-muted-fg)] hover:border-[var(--project-accent)] hover:text-[var(--ui-fg)] disabled:opacity-30"
                                                            >
                                                                {glyph}
                                                            </button>
                                                        ))}
                                                    </div>
                                                )}
                                            </article>
                                        </li>
                                    );
                                })}
                                {showEndIndicator && (
                                    <li
                                        data-testid="kanban-drop-indicator"
                                        className="h-1 rounded-full bg-[var(--project-accent)]"
                                    />
                                )}
                                {col.cards.length === 0 && !showEndIndicator && (
                                    <li className="rounded-md border border-dashed border-[var(--ui-border)] p-3 text-center text-[11px] text-[var(--ui-muted-fg)]">
                                        {canEdit ? 'ここにドロップ' : 'タスクなし'}
                                    </li>
                                )}
                            </ol>
                        </section>
                    );
                })}
            </div>

            {modal && (
                <TaskModal
                    projectSlug={project.slug}
                    editingTask={modal.editing}
                    initialStatus={modal.status}
                    members={members}
                    documents={documents}
                    nodeSuggestions={nodeSuggestions}
                    onClose={() => setModal(null)}
                    onSaved={() => {
                        setModal(null);
                        router.reload({ only: ['tasks'] });
                    }}
                />
            )}
        </div>
    );
}
