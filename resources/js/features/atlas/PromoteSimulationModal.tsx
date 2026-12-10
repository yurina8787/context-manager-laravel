import { useState } from 'react';

import { errorClass, inputClass, primaryButton, secondaryButton } from '../../components/ui';
import { apiJson } from '../../lib/api';
import type { DocumentRecord, SimulationRecord } from '../../types';

const CATEGORIES = [
    'spec',
    'decision',
    'architecture',
    'guide',
    'usecase',
    'flow',
    'diagram',
    'mockup',
    'reference',
    'skill',
] as const;

interface PromoteSimulationModalProps {
    projectSlug: string;
    simulation: SimulationRecord;
    documents: DocumentRecord[];
    onClose: () => void;
    onPromoted: (doc: DocumentRecord) => void;
}

export default function PromoteSimulationModal({
    projectSlug,
    simulation,
    documents,
    onClose,
    onPromoted,
}: PromoteSimulationModalProps) {
    const [slug, setSlug] = useState(simulation.slug);
    const [category, setCategory] = useState<string>(simulation.format === 'html' ? 'mockup' : 'decision');
    const [status, setStatus] = useState('active');
    const [tagsText, setTagsText] = useState('');
    const [evidenceText, setEvidenceText] = useState('');
    const [confirmReplace, setConfirmReplace] = useState(false);
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState<string | null>(null);

    const existingDoc = documents.find((d) => d.slug === slug.trim()) ?? null;

    async function handleSubmit(e: React.FormEvent) {
        e.preventDefault();
        if (existingDoc && !confirmReplace) {
            setError('同名の正式ドキュメントが存在します。上書き確認にチェックを入れてください。');
            return;
        }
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
            const data = await apiJson<{ document: DocumentRecord }>(
                `/projects/${projectSlug}/simulations/${simulation.id}/promote`,
                {
                    method: 'POST',
                    body: {
                        slug: slug.trim(),
                        category,
                        status,
                        tags,
                        evidence,
                        expectedUpdatedAt: existingDoc ? existingDoc.updated_at : null,
                    },
                },
            );
            onPromoted(data.document);
        } catch (err) {
            setError(err instanceof Error ? err.message : '昇格に失敗しました。');
            setSaving(false);
        }
    }

    return (
        <div
            role="dialog"
            aria-modal="true"
            aria-label="正式ドキュメントへ昇格"
            data-testid="promote-modal"
            className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4"
            onClick={onClose}
        >
            <form
                onSubmit={(e) => void handleSubmit(e)}
                onClick={(e) => e.stopPropagation()}
                className="flex w-full max-w-lg flex-col overflow-hidden rounded-xl border border-[var(--ui-border)] bg-[var(--ui-card)] shadow-2xl"
            >
                <div className="flex items-center justify-between border-b border-[var(--ui-border)] bg-[var(--ui-muted)] px-4 py-3">
                    <h2 className="text-sm font-bold text-[var(--ui-fg)]">意思決定して正式ドキュメントへ昇格</h2>
                    <button type="button" onClick={onClose} className={secondaryButton}>
                        閉じる
                    </button>
                </div>

                <div className="flex flex-col gap-3 p-4">
                    <p className="m-0 text-xs text-[var(--ui-muted-fg)]">
                        一時シミュレーション「{simulation.title}
                        」を正式ドキュメント（正本）として昇格します。昇格には決定根拠（Evidence）が必須です。
                    </p>

                    <div>
                        <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                            正式スラッグ (kebab-case)
                        </label>
                        <input
                            data-testid="promote-slug"
                            required
                            value={slug}
                            onChange={(e) => {
                                setSlug(e.target.value);
                                setConfirmReplace(false);
                            }}
                            className={inputClass}
                        />
                        {existingDoc && (
                            <label className="mt-2 flex items-start gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 p-2 text-xs text-[var(--ui-fg)]">
                                <input
                                    type="checkbox"
                                    data-testid="promote-confirm-replace"
                                    checked={confirmReplace}
                                    onChange={(e) => setConfirmReplace(e.target.checked)}
                                    className="mt-0.5"
                                />
                                <span>
                                    既存の正式ドキュメント「{existingDoc.title}」（{existingDoc.slug}
                                    ）を上書き更新することを承認する
                                </span>
                            </label>
                        )}
                    </div>

                    <div className="grid grid-cols-2 gap-3">
                        <div>
                            <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                                カテゴリ
                            </label>
                            <select
                                data-testid="promote-category"
                                value={category}
                                onChange={(e) => setCategory(e.target.value)}
                                className={inputClass}
                            >
                                {CATEGORIES.map((cat) => (
                                    <option key={cat} value={cat}>
                                        {cat}
                                    </option>
                                ))}
                            </select>
                        </div>
                        <div>
                            <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                                ステータス
                            </label>
                            <select value={status} onChange={(e) => setStatus(e.target.value)} className={inputClass}>
                                <option value="active">active</option>
                                <option value="draft">draft</option>
                            </select>
                        </div>
                    </div>

                    <div>
                        <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                            タグ (カンマ区切り・任意)
                        </label>
                        <input
                            value={tagsText}
                            onChange={(e) => setTagsText(e.target.value)}
                            placeholder="decision, ui"
                            className={inputClass}
                        />
                    </div>

                    <div>
                        <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                            決定根拠 Evidence (1行1件・必須)
                        </label>
                        <textarea
                            data-testid="promote-evidence"
                            required
                            rows={3}
                            value={evidenceText}
                            onChange={(e) => setEvidenceText(e.target.value)}
                            placeholder="例: issue:#5 承認済み&#10;adr:2026-12-10"
                            className={`${inputClass} font-mono text-xs`}
                        />
                    </div>

                    {error && (
                        <p role="alert" data-testid="promote-error" className={errorClass}>
                            {error}
                        </p>
                    )}
                </div>

                <div className="flex justify-end gap-2 border-t border-[var(--ui-border)] bg-[var(--ui-muted)] px-4 py-3">
                    <button type="button" onClick={onClose} className={secondaryButton}>
                        キャンセル
                    </button>
                    <button type="submit" data-testid="promote-submit" disabled={saving} className={primaryButton}>
                        {saving ? '昇格中...' : '正式ドキュメントへ昇格'}
                    </button>
                </div>
            </form>
        </div>
    );
}
