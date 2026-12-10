import { useState } from 'react';

import { dangerButton, errorClass, inputClass, primaryButton, secondaryButton } from '../../components/ui';
import { ApiError, apiJson } from '../../lib/api';
import type { DocumentRecord } from '../../types';

const CATEGORIES = [
    { value: 'usecase', label: 'usecase (ユースケース)' },
    { value: 'architecture', label: 'architecture (全体構成)' },
    { value: 'guide', label: 'guide (ガイド)' },
    { value: 'flow', label: 'flow (フロー・状態遷移)' },
    { value: 'diagram', label: 'diagram (図表)' },
    { value: 'spec', label: 'spec (仕様・ER)' },
    { value: 'decision', label: 'decision (意思決定)' },
    { value: 'mockup', label: 'mockup (HTML モック)' },
    { value: 'reference', label: 'reference (リファレンス)' },
    { value: 'skill', label: 'skill (AI スキル)' },
] as const;

const STATUSES = ['active', 'draft', 'deprecated', 'archived'] as const;

const TEMPLATES: Array<{
    name: string;
    category: string;
    format: 'markdown' | 'html';
    body: string;
}> = [
    {
        name: 'ユースケース図',
        category: 'usecase',
        format: 'markdown',
        body: '## ユースケース概要\n\n```mermaid\nflowchart LR\n    User[ユーザー] --> Action[操作を実行]\n    Action --> Result[結果を確認]\n```\n',
    },
    {
        name: '状態遷移 (Statechart)',
        category: 'flow',
        format: 'markdown',
        body: '## 状態遷移\n\n```mermaid\nstateDiagram-v2\n    [*] --> Draft\n    Draft --> Active : 承認\n    Active --> Archived : 終了\n```\n',
    },
    {
        name: 'シーケンス図',
        category: 'flow',
        format: 'markdown',
        body: '## シーケンス\n\n```mermaid\nsequenceDiagram\n    participant Client\n    participant Server\n    Client->>Server: Request\n    Server-->>Client: Response\n```\n',
    },
    {
        name: 'DB ER 定義',
        category: 'spec',
        format: 'markdown',
        body: '## テーブル定義\n\n```er\n[\n  {\n    "name": "ExampleTable",\n    "kind": "table",\n    "logicalName": "サンプルテーブル",\n    "fields": [\n      { "name": "id", "type": "bigint", "key": "pk" },\n      { "name": "name", "type": "text" }\n    ]\n  }\n]\n```\n',
    },
    {
        name: 'HTML モック',
        category: 'mockup',
        format: 'html',
        body: '<!doctype html>\n<html lang="ja">\n<head>\n<meta charset="utf-8">\n<style>body{font-family:system-ui,sans-serif;padding:24px;background:#f8fafc;color:#0f172a;}</style>\n</head>\n<body>\n<h1>画面モック</h1>\n<p>自己完結型の HTML モックアップです。</p>\n</body>\n</html>\n',
    },
];

interface DocumentModalProps {
    projectSlug: string;
    editingDoc: DocumentRecord | null;
    onClose: () => void;
    onSaved: (doc: DocumentRecord) => void;
    onDeleted?: (slug: string) => void;
}

export default function DocumentModal({ projectSlug, editingDoc, onClose, onSaved, onDeleted }: DocumentModalProps) {
    const [slug, setSlug] = useState(editingDoc?.slug ?? '');
    const [title, setTitle] = useState(editingDoc?.title ?? '');
    const [summary, setSummary] = useState(editingDoc?.summary ?? '');
    const [category, setCategory] = useState(editingDoc?.category ?? 'usecase');
    const [status, setStatus] = useState(editingDoc?.status ?? 'active');
    const [format, setFormat] = useState<'markdown' | 'html'>(editingDoc?.format ?? 'markdown');
    const [tagsText, setTagsText] = useState((editingDoc?.tags ?? []).join(', '));
    const [evidenceText, setEvidenceText] = useState((editingDoc?.evidence ?? []).join('\n'));
    const [body, setBody] = useState(editingDoc?.body ?? '');
    const [saving, setSaving] = useState(false);
    const [deleting, setDeleting] = useState(false);
    const [error, setError] = useState<string | null>(null);

    function applyTemplate(tpl: (typeof TEMPLATES)[number]) {
        setCategory(tpl.category);
        setFormat(tpl.format);
        setBody(tpl.body);
    }

    async function handleSubmit(e: React.FormEvent) {
        e.preventDefault();
        setSaving(true);
        setError(null);

        const tags = tagsText
            .split(',')
            .map((t) => t.trim())
            .filter(Boolean);
        const evidence = evidenceText
            .split('\n')
            .map((ev) => ev.trim())
            .filter(Boolean);

        try {
            const data = await apiJson<{ document: DocumentRecord }>(`/projects/${projectSlug}/docs`, {
                method: 'POST',
                body: {
                    slug: slug.trim(),
                    title: title.trim(),
                    summary: summary.trim(),
                    category,
                    status,
                    format,
                    tags,
                    evidence,
                    body,
                    expectedUpdatedAt: editingDoc ? editingDoc.updated_at : null,
                },
            });
            onSaved(data.document);
        } catch (err) {
            if (err instanceof ApiError && err.status === 409) {
                setError(
                    editingDoc
                        ? '他のユーザーによって更新されています（409 Conflict）。画面を再読込してください。'
                        : '同じスラッグのドキュメントが既に存在します（409 Conflict）。別のスラッグを指定するか既存ドキュメントを編集してください。',
                );
            } else {
                setError(err instanceof Error ? err.message : '保存に失敗しました。');
            }
        } finally {
            setSaving(false);
        }
    }

    async function handleDelete() {
        if (!editingDoc) {
            return;
        }
        setDeleting(true);
        setError(null);
        try {
            await apiJson<void>(`/projects/${projectSlug}/docs/${editingDoc.slug}`, { method: 'DELETE' });
            onDeleted?.(editingDoc.slug);
        } catch (err) {
            setError(err instanceof Error ? err.message : '削除に失敗しました。');
            setDeleting(false);
        }
    }

    return (
        <div
            role="dialog"
            aria-modal="true"
            aria-label={editingDoc ? 'ドキュメント編集' : '新規ドキュメント作成'}
            data-testid="document-modal"
            className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4"
            onClick={onClose}
        >
            <form
                onSubmit={(e) => void handleSubmit(e)}
                onClick={(e) => e.stopPropagation()}
                className="flex max-h-[90vh] w-full max-w-3xl flex-col overflow-hidden rounded-xl border border-[var(--ui-border)] bg-[var(--ui-card)] shadow-2xl"
            >
                <div className="flex items-center justify-between border-b border-[var(--ui-border)] bg-[var(--ui-muted)] px-4 py-3">
                    <h2 className="text-sm font-bold text-[var(--ui-fg)]">
                        {editingDoc ? `ドキュメント編集: ${editingDoc.slug}` : '新規ドキュメント作成'}
                    </h2>
                    <button type="button" onClick={onClose} className={secondaryButton}>
                        閉じる
                    </button>
                </div>

                <div className="flex flex-1 flex-col gap-3 overflow-y-auto p-4">
                    {!editingDoc && (
                        <div>
                            <div className="mb-1.5 text-xs font-semibold text-[var(--ui-muted-fg)]">
                                テンプレートから開始
                            </div>
                            <div className="flex flex-wrap gap-1.5">
                                {TEMPLATES.map((tpl) => (
                                    <button
                                        key={tpl.name}
                                        type="button"
                                        onClick={() => applyTemplate(tpl)}
                                        className="rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2.5 py-1 text-xs font-medium text-[var(--ui-fg)] hover:border-[var(--project-accent)]"
                                    >
                                        {tpl.name}
                                    </button>
                                ))}
                            </div>
                        </div>
                    )}

                    <div className="grid gap-3 sm:grid-cols-2">
                        <div>
                            <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                                スラッグ (kebab-case 必須)
                            </label>
                            <input
                                data-testid="doc-slug-input"
                                required
                                disabled={Boolean(editingDoc)}
                                value={slug}
                                onChange={(e) => setSlug(e.target.value)}
                                placeholder="例: auth-statechart"
                                className={inputClass}
                            />
                        </div>
                        <div>
                            <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                                タイトル (必須)
                            </label>
                            <input
                                data-testid="doc-title-input"
                                required
                                value={title}
                                onChange={(e) => setTitle(e.target.value)}
                                placeholder="例: 認証・招待の状態遷移"
                                className={inputClass}
                            />
                        </div>
                    </div>

                    <div>
                        <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">概要</label>
                        <input
                            value={summary}
                            onChange={(e) => setSummary(e.target.value)}
                            placeholder="1〜2行の要約"
                            className={inputClass}
                        />
                    </div>

                    <div className="grid gap-3 sm:grid-cols-3">
                        <div>
                            <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                                カテゴリ
                            </label>
                            <select
                                value={category}
                                onChange={(e) => setCategory(e.target.value)}
                                className={inputClass}
                            >
                                {CATEGORIES.map((c) => (
                                    <option key={c.value} value={c.value}>
                                        {c.label}
                                    </option>
                                ))}
                            </select>
                        </div>
                        <div>
                            <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                                ステータス
                            </label>
                            <select value={status} onChange={(e) => setStatus(e.target.value)} className={inputClass}>
                                {STATUSES.map((s) => (
                                    <option key={s} value={s}>
                                        {s}
                                    </option>
                                ))}
                            </select>
                        </div>
                        <div>
                            <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">形式</label>
                            <select
                                value={format}
                                onChange={(e) => setFormat(e.target.value as 'markdown' | 'html')}
                                className={inputClass}
                            >
                                <option value="markdown">markdown</option>
                                <option value="html">html</option>
                            </select>
                        </div>
                    </div>

                    <div className="grid gap-3 sm:grid-cols-2">
                        <div>
                            <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                                事実根拠 Evidence (1行1件・必須)
                            </label>
                            <textarea
                                data-testid="doc-evidence-input"
                                required
                                rows={2}
                                value={evidenceText}
                                onChange={(e) => setEvidenceText(e.target.value)}
                                placeholder="例: file:routes/web.go&#10;issue:#5"
                                className={`${inputClass} font-mono text-xs`}
                            />
                        </div>
                        <div>
                            <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                                タグ (カンマ区切り)
                            </label>
                            <input
                                value={tagsText}
                                onChange={(e) => setTagsText(e.target.value)}
                                placeholder="auth, diagram"
                                className={inputClass}
                            />
                        </div>
                    </div>

                    <div>
                        <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                            本文 ({format})
                        </label>
                        <textarea
                            data-testid="doc-body-input"
                            rows={10}
                            value={body}
                            onChange={(e) => setBody(e.target.value)}
                            className={`${inputClass} font-mono text-xs`}
                        />
                    </div>

                    {error && (
                        <p role="alert" data-testid="doc-modal-error" className={errorClass}>
                            {error}
                        </p>
                    )}
                </div>

                <div className="flex items-center justify-between border-t border-[var(--ui-border)] bg-[var(--ui-muted)] px-4 py-3">
                    <div>
                        {editingDoc && onDeleted && (
                            <button
                                type="button"
                                disabled={deleting}
                                onClick={() => void handleDelete()}
                                className={dangerButton}
                            >
                                {deleting ? '削除中...' : 'ドキュメントを削除'}
                            </button>
                        )}
                    </div>
                    <div className="flex gap-2">
                        <button type="button" onClick={onClose} className={secondaryButton}>
                            キャンセル
                        </button>
                        <button type="submit" data-testid="doc-save-button" disabled={saving} className={primaryButton}>
                            {saving ? '保存中...' : '保存する'}
                        </button>
                    </div>
                </div>
            </form>
        </div>
    );
}
