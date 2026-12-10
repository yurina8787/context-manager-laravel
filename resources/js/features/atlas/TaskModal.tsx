import { useState } from 'react';

import { dangerButton, errorClass, inputClass, primaryButton, secondaryButton } from '../../components/ui';
import { apiJson } from '../../lib/api';
import type { DocumentRecord, ProjectMember, TaskRecord, TaskStatus } from '../../types';
import { TASK_COLUMNS } from './taskLinks';

interface TaskModalProps {
    projectSlug: string;
    editingTask: TaskRecord | null;
    initialStatus: TaskStatus;
    members: ProjectMember[];
    documents: DocumentRecord[];
    nodeSuggestions: string[];
    onClose: () => void;
    onSaved: () => void;
}

const labelClass = 'mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]';

export default function TaskModal({
    projectSlug,
    editingTask,
    initialStatus,
    members,
    documents,
    nodeSuggestions,
    onClose,
    onSaved,
}: TaskModalProps) {
    const [title, setTitle] = useState(editingTask?.title ?? '');
    const [description, setDescription] = useState(editingTask?.description ?? '');
    const [status, setStatus] = useState<TaskStatus>(editingTask?.status ?? initialStatus);
    const [assignee, setAssignee] = useState(editingTask?.assignee_user_id ? String(editingTask.assignee_user_id) : '');
    const [docId, setDocId] = useState(editingTask?.linked_doc_id ? String(editingTask.linked_doc_id) : '');
    const [node, setNode] = useState(editingTask?.linked_node ?? '');
    const [saving, setSaving] = useState(false);
    const [deleting, setDeleting] = useState(false);
    const [error, setError] = useState<string | null>(null);

    const base = `/projects/${projectSlug}/tasks`;

    async function handleSubmit(e: React.FormEvent) {
        e.preventDefault();
        setSaving(true);
        setError(null);
        const body = {
            title: title.trim(),
            description,
            status,
            assignee_user_id: assignee ? Number(assignee) : null,
            linked_doc_id: docId ? Number(docId) : null,
            linked_node: node.trim() || null,
        };
        try {
            await apiJson(editingTask ? `${base}/${editingTask.id}` : base, {
                method: editingTask ? 'PATCH' : 'POST',
                body,
            });
            onSaved();
        } catch (err) {
            setError(err instanceof Error ? err.message : '保存に失敗しました。');
            setSaving(false);
        }
    }

    async function handleDelete() {
        if (!editingTask) {
            return;
        }
        setDeleting(true);
        setError(null);
        try {
            await apiJson<void>(`${base}/${editingTask.id}`, { method: 'DELETE' });
            onSaved();
        } catch (err) {
            setError(err instanceof Error ? err.message : '削除に失敗しました。');
            setDeleting(false);
        }
    }

    return (
        <div
            role="dialog"
            aria-modal="true"
            aria-label={editingTask ? 'タスク編集' : '新規タスク作成'}
            data-testid="task-modal"
            className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4"
            onClick={onClose}
        >
            <form
                onSubmit={(e) => void handleSubmit(e)}
                onClick={(e) => e.stopPropagation()}
                className="flex max-h-[90vh] w-full max-w-xl flex-col overflow-hidden rounded-xl border border-[var(--ui-border)] bg-[var(--ui-card)] shadow-2xl"
            >
                <div className="flex items-center justify-between border-b border-[var(--ui-border)] bg-[var(--ui-muted)] px-4 py-3">
                    <h2 className="text-sm font-bold text-[var(--ui-fg)]">
                        {editingTask ? 'タスク編集' : '新規タスク作成'}
                    </h2>
                    <button type="button" onClick={onClose} className={secondaryButton}>
                        閉じる
                    </button>
                </div>

                <div className="flex flex-1 flex-col gap-3 overflow-y-auto p-4">
                    {editingTask && editingTask.source !== 'manual' && (
                        <p className="rounded-md border border-[var(--ui-border)] bg-[var(--ui-muted)] px-3 py-2 text-xs text-[var(--ui-muted-fg)]">
                            GitHub 同期カードのタイトル・説明は次回の同期で GitHub
                            の最新内容に更新されます（列・担当者・関連ドキュメント／ノードは保持されます）。
                        </p>
                    )}
                    <div>
                        <label htmlFor="task-title" className={labelClass}>
                            タイトル (必須)
                        </label>
                        <input
                            id="task-title"
                            data-testid="task-title-input"
                            required
                            maxLength={200}
                            value={title}
                            onChange={(e) => setTitle(e.target.value)}
                            className={inputClass}
                        />
                    </div>

                    <div>
                        <label htmlFor="task-description" className={labelClass}>
                            説明
                        </label>
                        <textarea
                            id="task-description"
                            data-testid="task-description-input"
                            rows={4}
                            maxLength={20000}
                            value={description}
                            onChange={(e) => setDescription(e.target.value)}
                            className={inputClass}
                        />
                    </div>

                    <div className="grid gap-3 sm:grid-cols-2">
                        <div>
                            <label htmlFor="task-status" className={labelClass}>
                                ステータス
                            </label>
                            <select
                                id="task-status"
                                data-testid="task-status-select"
                                value={status}
                                onChange={(e) => setStatus(e.target.value as TaskStatus)}
                                className={inputClass}
                            >
                                {TASK_COLUMNS.map((col) => (
                                    <option key={col.status} value={col.status}>
                                        {col.label}
                                    </option>
                                ))}
                            </select>
                        </div>
                        <div>
                            <label htmlFor="task-assignee" className={labelClass}>
                                担当者
                            </label>
                            <select
                                id="task-assignee"
                                data-testid="task-assignee-select"
                                value={assignee}
                                onChange={(e) => setAssignee(e.target.value)}
                                className={inputClass}
                            >
                                <option value="">未割り当て</option>
                                {members.map((m) => (
                                    <option key={m.user_id} value={String(m.user_id)}>
                                        {m.name}
                                    </option>
                                ))}
                            </select>
                        </div>
                    </div>

                    <div className="grid gap-3 sm:grid-cols-2">
                        <div>
                            <label htmlFor="task-doc" className={labelClass}>
                                関連ドキュメント
                            </label>
                            <select
                                id="task-doc"
                                data-testid="task-doc-select"
                                value={docId}
                                onChange={(e) => setDocId(e.target.value)}
                                className={inputClass}
                            >
                                <option value="">なし</option>
                                {documents.map((d) => (
                                    <option key={d.id} value={String(d.id)}>
                                        {d.title} ({d.slug})
                                    </option>
                                ))}
                            </select>
                        </div>
                        <div>
                            <label htmlFor="task-node" className={labelClass}>
                                関連ノード (状態名・テーブル名・見出し)
                            </label>
                            <input
                                id="task-node"
                                data-testid="task-node-input"
                                list="task-node-suggestions"
                                maxLength={200}
                                value={node}
                                onChange={(e) => setNode(e.target.value)}
                                placeholder="例: Order / Paid"
                                className={`${inputClass} font-mono`}
                            />
                            <datalist id="task-node-suggestions">
                                {nodeSuggestions.map((s) => (
                                    <option key={s} value={s} />
                                ))}
                            </datalist>
                        </div>
                    </div>
                    {nodeSuggestions.length > 0 && (
                        <div className="flex flex-wrap gap-1" aria-label="関連ノードの候補">
                            {nodeSuggestions.slice(0, 16).map((s) => (
                                <button
                                    key={s}
                                    type="button"
                                    data-testid={`task-node-suggestion-${s}`}
                                    onClick={() => setNode(s)}
                                    className="rounded border border-[var(--ui-border)] bg-[var(--ui-bg)] px-1.5 py-0.5 font-mono text-[11px] text-[var(--ui-muted-fg)] hover:border-[var(--project-accent)] hover:text-[var(--ui-fg)]"
                                >
                                    {s}
                                </button>
                            ))}
                        </div>
                    )}

                    {error && (
                        <p role="alert" data-testid="task-modal-error" className={errorClass}>
                            {error}
                        </p>
                    )}
                </div>

                <div className="flex items-center justify-between border-t border-[var(--ui-border)] bg-[var(--ui-muted)] px-4 py-3">
                    <div>
                        {editingTask && (
                            <button
                                type="button"
                                data-testid="task-delete-button"
                                disabled={deleting}
                                onClick={() => void handleDelete()}
                                className={dangerButton}
                            >
                                {deleting ? '削除中...' : 'タスクを削除'}
                            </button>
                        )}
                    </div>
                    <div className="flex gap-2">
                        <button type="button" onClick={onClose} className={secondaryButton}>
                            キャンセル
                        </button>
                        <button
                            type="submit"
                            data-testid="task-save-button"
                            disabled={saving}
                            className={primaryButton}
                        >
                            {saving ? '保存中...' : '保存する'}
                        </button>
                    </div>
                </div>
            </form>
        </div>
    );
}
