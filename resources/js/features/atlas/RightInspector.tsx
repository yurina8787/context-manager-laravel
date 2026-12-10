import { useEffect, useState } from 'react';

import { dangerButton, inputClass, primaryButton, secondaryButton } from '../../components/ui';
import { ApiError, apiJson } from '../../lib/api';
import type { AtlasSnapshot, CommentRecord, DocumentRecord } from '../../types';

export type InspectorTab = 'detail' | 'comments' | 'references' | 'diagnostics';

interface RightInspectorProps {
    projectSlug: string;
    activeDoc: DocumentRecord | null;
    atlas: AtlasSnapshot;
    currentUserId: number | null;
    canModerateComments: boolean;
    selectedNode: string | null;
    onClearSelectedNode: () => void;
    activeTab: InspectorTab;
    onTabChange: (tab: InspectorTab) => void;
    onSelectDoc: (slug: string) => void;
    hidden: boolean;
}

export default function RightInspector({
    projectSlug,
    activeDoc,
    atlas,
    currentUserId,
    canModerateComments,
    selectedNode,
    onClearSelectedNode,
    activeTab,
    onTabChange,
    onSelectDoc,
    hidden,
}: RightInspectorProps) {
    const [comments, setComments] = useState<CommentRecord[]>([]);
    const [loadingComments, setLoadingComments] = useState(false);
    const [commentBody, setCommentBody] = useState('');
    const [commentError, setCommentError] = useState<string | null>(null);
    const [submitting, setSubmitting] = useState(false);
    const [editingId, setEditingId] = useState<number | null>(null);
    const [editingBody, setEditingBody] = useState('');

    const docSlug = activeDoc?.slug ?? null;

    useEffect(() => {
        setCommentBody('');
        setEditingId(null);
        setEditingBody('');
        setCommentError(null);

        if (!docSlug) {
            setComments([]);
            setLoadingComments(false);
            return;
        }

        const controller = new AbortController();
        let cancelled = false;
        setLoadingComments(true);

        void (async () => {
            try {
                const data = await apiJson<{ comments: CommentRecord[] }>(
                    `/projects/${projectSlug}/docs/${docSlug}/comments`,
                    { signal: controller.signal },
                );
                if (!cancelled) {
                    setComments(data.comments ?? []);
                }
            } catch (err) {
                if (!cancelled && !(err instanceof DOMException && err.name === 'AbortError')) {
                    setCommentError(err instanceof Error ? err.message : 'コメントの取得に失敗しました。');
                }
            } finally {
                if (!cancelled) {
                    setLoadingComments(false);
                }
            }
        })();

        return () => {
            cancelled = true;
            controller.abort();
        };
    }, [projectSlug, docSlug]);

    async function handlePostComment(e: React.FormEvent) {
        e.preventDefault();
        if (!docSlug || !commentBody.trim()) {
            return;
        }
        setSubmitting(true);
        setCommentError(null);
        try {
            const data = await apiJson<{ comment: CommentRecord }>(
                `/projects/${projectSlug}/docs/${docSlug}/comments`,
                {
                    method: 'POST',
                    body: {
                        body: commentBody.trim(),
                        anchor_node: selectedNode ? selectedNode : null,
                    },
                },
            );
            setComments((prev) => [...prev, data.comment]);
            setCommentBody('');
        } catch (err) {
            setCommentError(err instanceof ApiError ? err.message : 'コメント投稿に失敗しました。');
        } finally {
            setSubmitting(false);
        }
    }

    async function handleSaveEdit(commentId: number) {
        if (!docSlug || !editingBody.trim()) {
            return;
        }
        setCommentError(null);
        try {
            const data = await apiJson<{ comment: CommentRecord }>(
                `/projects/${projectSlug}/docs/${docSlug}/comments/${commentId}`,
                {
                    method: 'PATCH',
                    body: { body: editingBody.trim() },
                },
            );
            setComments((prev) => prev.map((c) => (c.id === commentId ? data.comment : c)));
            setEditingId(null);
            setEditingBody('');
        } catch (err) {
            setCommentError(err instanceof ApiError ? err.message : 'コメント更新に失敗しました。');
        }
    }

    async function handleDelete(commentId: number) {
        if (!docSlug) {
            return;
        }
        setCommentError(null);
        try {
            await apiJson<void>(`/projects/${projectSlug}/docs/${docSlug}/comments/${commentId}`, {
                method: 'DELETE',
            });
            setComments((prev) => prev.filter((c) => c.id !== commentId));
        } catch (err) {
            setCommentError(err instanceof ApiError ? err.message : 'コメント削除に失敗しました。');
        }
    }

    async function handleToggleResolve(comment: CommentRecord) {
        if (!docSlug) {
            return;
        }
        setCommentError(null);
        try {
            const data = await apiJson<{ comment: CommentRecord }>(
                `/projects/${projectSlug}/docs/${docSlug}/comments/${comment.id}/resolve`,
                {
                    method: 'POST',
                    body: { resolved: comment.resolved_at === null },
                },
            );
            setComments((prev) => prev.map((c) => (c.id === comment.id ? data.comment : c)));
        } catch (err) {
            setCommentError(err instanceof ApiError ? err.message : '解決状態の更新に失敗しました。');
        }
    }

    const atlasDoc = activeDoc ? (atlas.documents.find((d) => d.id === activeDoc.slug) ?? null) : null;
    const outgoingLinks = atlasDoc?.wikiLinks ?? [];
    const incomingLinks = activeDoc ? (atlas.atlas.backlinksByDoc?.[activeDoc.slug] ?? []) : [];
    const diagnostics = atlas.atlas.diagnostics ?? [];
    const unresolvedCount = comments.filter((c) => !c.resolved_at).length;

    const tabs: Array<{ key: InspectorTab; label: string }> = [
        { key: 'detail', label: '詳細' },
        { key: 'comments', label: `コメント${comments.length > 0 ? ` (${unresolvedCount})` : ''}` },
        { key: 'references', label: '参照' },
        { key: 'diagnostics', label: `検査${diagnostics.length > 0 ? ` (${diagnostics.length})` : ''}` },
    ];

    return (
        <aside
            data-testid="pane-right"
            hidden={hidden}
            aria-label="右インスペクタ"
            className="flex min-h-0 min-w-0 flex-col overflow-hidden border-l border-[var(--ui-border)] bg-[var(--ui-card)]"
        >
            <div
                role="tablist"
                aria-label="インスペクタタブ"
                className="flex shrink-0 border-b border-[var(--ui-border)] px-1.5"
            >
                {tabs.map((tab) => {
                    const active = activeTab === tab.key;
                    return (
                        <button
                            key={tab.key}
                            type="button"
                            role="tab"
                            data-testid={`inspector-tab-${tab.key}`}
                            aria-selected={active}
                            onClick={() => onTabChange(tab.key)}
                            className={`border-b-2 px-2 py-2.5 text-xs font-medium whitespace-nowrap transition-colors duration-150 ${
                                active
                                    ? 'border-[var(--project-accent)] font-semibold text-[var(--ui-fg)]'
                                    : 'border-transparent text-[var(--ui-muted-fg)] hover:text-[var(--ui-fg)]'
                            }`}
                        >
                            {tab.label}
                        </button>
                    );
                })}
            </div>

            <div className="flex flex-1 flex-col gap-3 overflow-y-auto p-3 text-[13px]">
                {activeTab === 'detail' && (
                    <>
                        {!activeDoc ? (
                            <p className="text-[var(--ui-muted-fg)]">フォーマルドキュメントを選択してください。</p>
                        ) : (
                            <div className="flex flex-col gap-3">
                                <div className="border-b border-[var(--ui-border)] pb-2.5">
                                    <div className="text-xs font-semibold text-[var(--ui-muted-fg)]">識別子</div>
                                    <div className="mt-0.5 font-mono text-xs text-[var(--ui-fg)]">{activeDoc.slug}</div>
                                </div>
                                <div className="grid grid-cols-2 gap-2 border-b border-[var(--ui-border)] pb-2.5">
                                    <div>
                                        <div className="text-xs font-semibold text-[var(--ui-muted-fg)]">カテゴリ</div>
                                        <div className="mt-0.5 text-[var(--ui-fg)]">{activeDoc.category}</div>
                                    </div>
                                    <div>
                                        <div className="text-xs font-semibold text-[var(--ui-muted-fg)]">
                                            ステータス
                                        </div>
                                        <div className="mt-0.5 text-[var(--ui-fg)]">{activeDoc.status}</div>
                                    </div>
                                    <div>
                                        <div className="text-xs font-semibold text-[var(--ui-muted-fg)]">形式</div>
                                        <div className="mt-0.5 font-mono text-xs text-[var(--ui-fg)]">
                                            {activeDoc.format}
                                        </div>
                                    </div>
                                </div>
                                <div className="border-b border-[var(--ui-border)] pb-2.5">
                                    <div className="text-xs font-semibold text-[var(--ui-muted-fg)]">作成・更新</div>
                                    <p className="mt-1 text-xs text-[var(--ui-fg)]">
                                        作成: {activeDoc.created_by_name}
                                    </p>
                                    <p className="text-[11px] tabular-nums text-[var(--ui-muted-fg)]">
                                        {new Date(activeDoc.created_at).toLocaleString()}
                                    </p>
                                    <p className="mt-1.5 text-xs text-[var(--ui-fg)]">
                                        更新: {activeDoc.updated_by_name}
                                    </p>
                                    <p className="text-[11px] tabular-nums text-[var(--ui-muted-fg)]">
                                        {new Date(activeDoc.updated_at).toLocaleString()}
                                    </p>
                                </div>
                                <div className="border-b border-[var(--ui-border)] pb-2.5">
                                    <div className="mb-1 text-xs font-semibold text-[var(--ui-muted-fg)]">
                                        事実根拠 (Evidence)
                                    </div>
                                    {(activeDoc.evidence ?? []).length === 0 ? (
                                        <p className="text-xs text-[var(--ui-muted-fg)]">なし</p>
                                    ) : (
                                        <ul className="flex flex-col gap-1">
                                            {(activeDoc.evidence ?? []).map((ev, i) => (
                                                <li
                                                    key={i}
                                                    className="rounded border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2 py-1 font-mono text-[11.5px] break-all text-[var(--ui-fg)]"
                                                >
                                                    {ev}
                                                </li>
                                            ))}
                                        </ul>
                                    )}
                                </div>
                                <div>
                                    <div className="mb-1 text-xs font-semibold text-[var(--ui-muted-fg)]">タグ</div>
                                    {(activeDoc.tags ?? []).length === 0 ? (
                                        <p className="text-xs text-[var(--ui-muted-fg)]">なし</p>
                                    ) : (
                                        <div className="flex flex-wrap gap-1.5">
                                            {(activeDoc.tags ?? []).map((tag) => (
                                                <span
                                                    key={tag}
                                                    className="rounded border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2 py-0.5 text-xs text-[var(--ui-muted-fg)]"
                                                >
                                                    #{tag}
                                                </span>
                                            ))}
                                        </div>
                                    )}
                                </div>
                            </div>
                        )}
                    </>
                )}

                {activeTab === 'comments' && (
                    <>
                        {!activeDoc ? (
                            <p className="text-[var(--ui-muted-fg)]">
                                コメントは正式ドキュメントに対して投稿できます。
                            </p>
                        ) : (
                            <div className="flex flex-col gap-3">
                                {commentError && (
                                    <p role="alert" className="text-xs text-[var(--ui-destructive)]">
                                        {commentError}
                                    </p>
                                )}

                                {loadingComments ? (
                                    <p className="text-xs text-[var(--ui-muted-fg)]">読み込み中...</p>
                                ) : comments.length === 0 ? (
                                    <p className="text-xs text-[var(--ui-muted-fg)]">まだコメントはありません。</p>
                                ) : (
                                    <div className="flex flex-col gap-2" data-testid="comment-list">
                                        {comments.map((comment) => {
                                            const isOwn =
                                                currentUserId !== null && comment.created_by_user_id === currentUserId;
                                            const isResolved = comment.resolved_at !== null;
                                            const isEditing = editingId === comment.id;

                                            return (
                                                <div
                                                    key={comment.id}
                                                    data-testid={`comment-item-${comment.id}`}
                                                    className={`flex flex-col gap-1.5 rounded-lg border border-[var(--ui-border)] bg-[var(--ui-bg)] p-2.5 ${
                                                        isResolved ? 'opacity-60' : ''
                                                    }`}
                                                >
                                                    <div className="flex items-center justify-between gap-2 text-xs">
                                                        <strong className="text-[var(--ui-fg)]">
                                                            {comment.created_by_name}
                                                        </strong>
                                                        <span
                                                            data-testid={`comment-status-${comment.id}`}
                                                            className={`rounded px-1.5 py-0.5 text-[11px] font-medium ${
                                                                isResolved
                                                                    ? 'bg-[var(--ui-success-surface)] text-[var(--ui-success)]'
                                                                    : 'bg-[var(--ui-muted)] text-[var(--ui-muted-fg)]'
                                                            }`}
                                                        >
                                                            {isResolved ? '解決済み' : '未解決'}
                                                        </span>
                                                    </div>

                                                    {comment.anchor_node && (
                                                        <div className="font-mono text-[11px] text-[var(--project-accent)]">
                                                            対象ノード: {comment.anchor_node}
                                                        </div>
                                                    )}

                                                    {isEditing ? (
                                                        <div className="flex flex-col gap-1.5">
                                                            <textarea
                                                                value={editingBody}
                                                                onChange={(e) => setEditingBody(e.target.value)}
                                                                rows={3}
                                                                className={inputClass}
                                                            />
                                                            <div className="flex gap-1.5">
                                                                <button
                                                                    type="button"
                                                                    className={primaryButton}
                                                                    onClick={() => void handleSaveEdit(comment.id)}
                                                                >
                                                                    保存
                                                                </button>
                                                                <button
                                                                    type="button"
                                                                    className={secondaryButton}
                                                                    onClick={() => setEditingId(null)}
                                                                >
                                                                    キャンセル
                                                                </button>
                                                            </div>
                                                        </div>
                                                    ) : (
                                                        <p className="m-0 whitespace-pre-wrap text-[13px] text-[var(--ui-fg)]">
                                                            {comment.body}
                                                        </p>
                                                    )}

                                                    <div className="flex flex-wrap items-center justify-between gap-1 pt-1 text-[11px] text-[var(--ui-muted-fg)]">
                                                        <span className="tabular-nums">
                                                            {new Date(comment.created_at).toLocaleString()}
                                                        </span>
                                                        <div className="flex flex-wrap gap-1.5">
                                                            {canModerateComments && (
                                                                <button
                                                                    type="button"
                                                                    data-testid={`comment-resolve-${comment.id}`}
                                                                    onClick={() => void handleToggleResolve(comment)}
                                                                    className="rounded border border-[var(--ui-border)] px-1.5 py-0.5 text-[11px] text-[var(--ui-fg)] hover:bg-[var(--ui-secondary)]"
                                                                >
                                                                    {isResolved ? '再開' : '解決にする'}
                                                                </button>
                                                            )}
                                                            {isOwn && !isEditing && (
                                                                <button
                                                                    type="button"
                                                                    onClick={() => {
                                                                        setEditingId(comment.id);
                                                                        setEditingBody(comment.body);
                                                                    }}
                                                                    className="rounded border border-[var(--ui-border)] px-1.5 py-0.5 text-[11px] text-[var(--ui-fg)] hover:bg-[var(--ui-secondary)]"
                                                                >
                                                                    編集
                                                                </button>
                                                            )}
                                                            {(isOwn || canModerateComments) && (
                                                                <button
                                                                    type="button"
                                                                    onClick={() => void handleDelete(comment.id)}
                                                                    className={`${dangerButton} !px-1.5 !py-0.5 !text-[11px]`}
                                                                >
                                                                    削除
                                                                </button>
                                                            )}
                                                        </div>
                                                    </div>
                                                </div>
                                            );
                                        })}
                                    </div>
                                )}

                                <form
                                    onSubmit={(e) => void handlePostComment(e)}
                                    className="flex flex-col gap-2 border-t border-[var(--ui-border)] pt-3"
                                >
                                    {selectedNode && (
                                        <div className="flex items-center justify-between rounded bg-[var(--ui-muted)] px-2 py-1 text-xs">
                                            <span className="truncate font-mono text-[var(--project-accent)]">
                                                アンカー: {selectedNode}
                                            </span>
                                            <button
                                                type="button"
                                                onClick={onClearSelectedNode}
                                                className="ml-2 text-[var(--ui-muted-fg)] hover:text-[var(--ui-fg)]"
                                            >
                                                ×
                                            </button>
                                        </div>
                                    )}
                                    <textarea
                                        data-testid="comment-body-input"
                                        rows={3}
                                        value={commentBody}
                                        onChange={(e) => setCommentBody(e.target.value)}
                                        placeholder="ドキュメントへのメモ・質問・レビューを入力..."
                                        className={inputClass}
                                    />
                                    <button
                                        type="submit"
                                        data-testid="comment-submit"
                                        disabled={submitting || !commentBody.trim()}
                                        className={primaryButton}
                                    >
                                        {submitting ? '投稿中...' : 'コメントを投稿'}
                                    </button>
                                </form>
                            </div>
                        )}
                    </>
                )}

                {activeTab === 'references' && (
                    <div className="flex flex-col gap-4">
                        <div>
                            <div className="mb-1.5 text-xs font-semibold text-[var(--ui-muted-fg)]">
                                参照先 (Wiki-links: {outgoingLinks.length})
                            </div>
                            {outgoingLinks.length === 0 ? (
                                <p className="text-xs text-[var(--ui-muted-fg)]">参照先リンクはありません。</p>
                            ) : (
                                <ul className="flex flex-col gap-1">
                                    {outgoingLinks.map((slug) => (
                                        <li key={slug}>
                                            <button
                                                type="button"
                                                onClick={() => onSelectDoc(slug)}
                                                className="w-full rounded border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2 py-1.5 text-left font-mono text-xs text-[var(--project-accent)] hover:border-[var(--project-accent)]"
                                            >
                                                → [[{slug}]]
                                            </button>
                                        </li>
                                    ))}
                                </ul>
                            )}
                        </div>
                        <div>
                            <div className="mb-1.5 text-xs font-semibold text-[var(--ui-muted-fg)]">
                                被参照 (Backlinks: {incomingLinks.length})
                            </div>
                            {incomingLinks.length === 0 ? (
                                <p className="text-xs text-[var(--ui-muted-fg)]">被参照リンクはありません。</p>
                            ) : (
                                <ul className="flex flex-col gap-1">
                                    {incomingLinks.map((slug) => (
                                        <li key={slug}>
                                            <button
                                                type="button"
                                                onClick={() => onSelectDoc(slug)}
                                                className="w-full rounded border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2 py-1.5 text-left font-mono text-xs text-[var(--project-accent)] hover:border-[var(--project-accent)]"
                                            >
                                                ← [[{slug}]]
                                            </button>
                                        </li>
                                    ))}
                                </ul>
                            )}
                        </div>
                    </div>
                )}

                {activeTab === 'diagnostics' && (
                    <div className="flex flex-col gap-2" data-testid="diagnostics-list">
                        {diagnostics.length === 0 ? (
                            <div className="rounded-lg border border-[var(--ui-success)]/30 bg-[var(--ui-success-surface)] p-3 text-xs text-[var(--ui-success)]">
                                診断警告・エラーは 0 件です。
                            </div>
                        ) : (
                            diagnostics.map((diag, idx) => (
                                <div
                                    key={`${diag.kind}-${diag.docId ?? ''}-${idx}`}
                                    className={`rounded-lg border p-2.5 text-xs ${
                                        diag.severity === 'error'
                                            ? 'border-[var(--ui-destructive)]/40 bg-[var(--ui-destructive-surface)]'
                                            : 'border-[var(--ui-warning)]/40 bg-[var(--ui-warning-surface)]'
                                    }`}
                                >
                                    <div className="flex items-center justify-between gap-2 font-semibold">
                                        <span>{diag.kind}</span>
                                        <span className="uppercase">{diag.severity}</span>
                                    </div>
                                    <p className="mt-1 text-[var(--ui-fg)]">{diag.message}</p>
                                    {diag.docId && (
                                        <button
                                            type="button"
                                            onClick={() => onSelectDoc(diag.docId!)}
                                            className="mt-1.5 font-mono text-[11px] text-[var(--project-accent)] underline"
                                        >
                                            {diag.docId} を開く →
                                        </button>
                                    )}
                                </div>
                            ))
                        )}
                    </div>
                )}
            </div>
        </aside>
    );
}
