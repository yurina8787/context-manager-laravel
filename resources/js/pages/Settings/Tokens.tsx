import { Head } from '@inertiajs/react';
import { useState } from 'react';

import { cardClass, dangerButton, errorClass, inputClass, primaryButton, secondaryButton } from '../../components/ui';
import AppLayout from '../../layouts/AppLayout';
import { apiJson } from '../../lib/api';
import type { PersonalAccessTokenRecord, Project } from '../../types';

const SCOPE_LABELS: Record<string, { label: string; desc: string }> = {
    'atlas:read': { label: 'atlas:read', desc: 'プロジェクト・文書・ER アトラスの読取' },
    'docs:write': { label: 'docs:write', desc: '事実ドキュメントの作成・更新・削除（Editor 以上）' },
    'simulations:write': { label: 'simulations:write', desc: '一時シミュレーションの提示（Editor 以上）' },
    'focus:write': { label: 'focus:write', desc: 'AI 追従ハイライトの送信' },
};

const EXPIRY_OPTIONS = [
    { value: '', label: '無期限' },
    { value: '7', label: '7 日間' },
    { value: '30', label: '30 日間' },
    { value: '90', label: '90 日間' },
];

interface Props {
    tokens: PersonalAccessTokenRecord[];
    projects: Project[];
    scopes: string[];
}

export default function Tokens({ tokens: initialTokens, projects, scopes }: Props) {
    const [tokens, setTokens] = useState<PersonalAccessTokenRecord[]>(initialTokens);
    const [name, setName] = useState('');
    const [selectedScopes, setSelectedScopes] = useState<string[]>(['atlas:read']);
    const [selectedProjectIds, setSelectedProjectIds] = useState<number[]>([]);
    const [expiryDays, setExpiryDays] = useState('30');
    const [submitting, setSubmitting] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [copied, setCopied] = useState(false);
    const [issued, setIssued] = useState<{ token: PersonalAccessTokenRecord; plaintext: string } | null>(null);

    function toggleScope(scope: string) {
        setSelectedScopes((prev) => (prev.includes(scope) ? prev.filter((s) => s !== scope) : [...prev, scope]));
    }

    function toggleProject(id: number) {
        setSelectedProjectIds((prev) => (prev.includes(id) ? prev.filter((p) => p !== id) : [...prev, id]));
    }

    async function handleCreate(e: React.FormEvent) {
        e.preventDefault();
        setError(null);
        if (!name.trim()) {
            setError('トークン名を入力してください。');
            return;
        }
        if (selectedScopes.length === 0) {
            setError('スコープを 1 つ以上選択してください。');
            return;
        }

        let expiresAt: string | null = null;
        if (expiryDays) {
            const days = Number(expiryDays);
            expiresAt = new Date(Date.now() + days * 24 * 60 * 60 * 1000).toISOString();
        }

        setSubmitting(true);
        try {
            const data = await apiJson<{ token: PersonalAccessTokenRecord; plaintext: string }>('/settings/tokens', {
                method: 'POST',
                body: {
                    name: name.trim(),
                    scopes: selectedScopes,
                    project_ids: selectedProjectIds,
                    expires_at: expiresAt,
                },
            });
            setIssued(data);
            setTokens((prev) => [data.token, ...prev]);
            setName('');
        } catch (err) {
            setError(err instanceof Error ? err.message : 'トークンの発行に失敗しました。');
        } finally {
            setSubmitting(false);
        }
    }

    async function handleRevoke(id: number) {
        setError(null);
        try {
            await apiJson<void>(`/settings/tokens/${id}`, { method: 'DELETE' });
            const now = new Date().toISOString();
            setTokens((prev) => prev.map((t) => (t.id === id ? { ...t, revoked_at: now } : t)));
        } catch (err) {
            setError(err instanceof Error ? err.message : 'トークンの失効に失敗しました。');
        }
    }

    const origin = typeof window !== 'undefined' ? window.location.origin : 'http://localhost:8000';
    const mcpSnippet = issued
        ? `# ローカル stdio MCP（シェル履歴に平文を残さない読み込み例）\nread -rs -p "CONTEXT_ATLAS_TOKEN: " CONTEXT_ATLAS_TOKEN && export CONTEXT_ATLAS_TOKEN\n./app mcp --token-env CONTEXT_ATLAS_TOKEN\n\n# Streamable HTTP MCP (AI 追従リアルタイム対応)\n# Endpoint: ${origin}/api/mcp\n# Header: Authorization: Bearer <発行済みトークン>`
        : '';

    return (
        <AppLayout title="API トークン (PAT / MCP)">
            <Head title="API トークン (PAT / MCP)" />

            <p className="mb-4 text-sm text-[var(--ui-muted-fg)]">
                AI エージェント（T3 Code / Claude / Cursor）や CLI から Context Atlas へ接続するためのスコープ付き
                Personal Access Token を管理します。実効権限は「自分の現在ロール ∩ トークンのスコープ ∩
                許可プロジェクト」で制限されます。
            </p>

            {issued && (
                <section
                    data-testid="pat-disclosure"
                    className="mb-6 rounded-[var(--ui-radius)] border border-emerald-500/40 bg-emerald-500/10 p-4"
                >
                    <h2 className="mb-1 text-sm font-bold text-[var(--ui-fg)]">
                        新しいトークン「{issued.token.name}」を発行しました（この 1 回のみ表示）
                    </h2>
                    <p className="mb-3 text-xs text-[var(--ui-muted-fg)]">
                        DB には SHA-256 ハッシュのみ保存されるため、この画面を閉じると再表示できません。
                    </p>
                    <div className="mb-3">
                        <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                            トークン平文
                        </label>
                        <input
                            readOnly
                            data-testid="pat-plaintext"
                            value={issued.plaintext}
                            className={`${inputClass} font-mono text-xs`}
                            onFocus={(e) => e.currentTarget.select()}
                        />
                    </div>
                    <div className="mb-3">
                        <div className="mb-1 flex items-center justify-between gap-2">
                            <label className="block text-xs font-semibold text-[var(--ui-muted-fg)]">
                                MCP 接続設定コマンド
                            </label>
                            <button
                                type="button"
                                className={secondaryButton}
                                onClick={() => {
                                    void navigator.clipboard?.writeText(mcpSnippet);
                                    setCopied(true);
                                }}
                            >
                                {copied ? 'コピーしました' : '設定例をコピー'}
                            </button>
                        </div>
                        <pre className="overflow-x-auto rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] p-2.5 font-mono text-xs text-[var(--ui-fg)]">
                            {mcpSnippet}
                        </pre>
                    </div>
                </section>
            )}

            <section className={`${cardClass} mb-6`}>
                <h2 className="mb-3 text-sm font-bold text-[var(--ui-fg)]">新規トークン発行</h2>
                <form onSubmit={(e) => void handleCreate(e)} className="flex flex-col gap-4">
                    <div className="grid gap-4 md:grid-cols-2">
                        <div>
                            <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                                トークン名（監査ログ・作成者表記に使用）
                            </label>
                            <input
                                data-testid="pat-name"
                                required
                                maxLength={100}
                                value={name}
                                onChange={(e) => setName(e.target.value)}
                                placeholder="例: claude-code, cursor-local"
                                className={inputClass}
                            />
                        </div>
                        <div>
                            <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                                有効期限
                            </label>
                            <select
                                data-testid="pat-expiry"
                                value={expiryDays}
                                onChange={(e) => setExpiryDays(e.target.value)}
                                className={inputClass}
                            >
                                {EXPIRY_OPTIONS.map((opt) => (
                                    <option key={opt.value} value={opt.value}>
                                        {opt.label}
                                    </option>
                                ))}
                            </select>
                        </div>
                    </div>

                    <div>
                        <span className="mb-1.5 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                            許可スコープ（必須）
                        </span>
                        <div className="grid gap-2 sm:grid-cols-2">
                            {scopes.map((scope) => {
                                const meta = SCOPE_LABELS[scope] ?? { label: scope, desc: '' };
                                const checked = selectedScopes.includes(scope);
                                return (
                                    <label
                                        key={scope}
                                        className="flex cursor-pointer items-start gap-2 rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] p-2.5 text-xs"
                                    >
                                        <input
                                            type="checkbox"
                                            data-testid={`pat-scope-${scope}`}
                                            checked={checked}
                                            onChange={() => toggleScope(scope)}
                                            className="mt-0.5"
                                        />
                                        <span>
                                            <strong className="block font-mono text-[var(--ui-fg)]">
                                                {meta.label}
                                            </strong>
                                            {meta.desc && (
                                                <span className="text-[var(--ui-muted-fg)]">{meta.desc}</span>
                                            )}
                                        </span>
                                    </label>
                                );
                            })}
                        </div>
                    </div>

                    {projects.length > 0 && (
                        <div>
                            <span className="mb-1.5 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                                対象プロジェクト制限（未選択の場合は自分が閲覧可能な全プロジェクト）
                            </span>
                            <div className="flex flex-wrap gap-2">
                                {projects.map((proj) => {
                                    const checked = selectedProjectIds.includes(proj.id);
                                    return (
                                        <label
                                            key={proj.id}
                                            className="flex cursor-pointer items-center gap-1.5 rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2.5 py-1.5 text-xs"
                                        >
                                            <input
                                                type="checkbox"
                                                data-testid={`pat-project-${proj.slug}`}
                                                checked={checked}
                                                onChange={() => toggleProject(proj.id)}
                                            />
                                            <span
                                                className="inline-block h-2.5 w-2.5 rounded-full"
                                                style={{ backgroundColor: proj.accent_color }}
                                            />
                                            <span>{proj.name}</span>
                                        </label>
                                    );
                                })}
                            </div>
                        </div>
                    )}

                    {error && (
                        <p role="alert" data-testid="pat-error" className={errorClass}>
                            {error}
                        </p>
                    )}

                    <div>
                        <button type="submit" data-testid="pat-create" disabled={submitting} className={primaryButton}>
                            {submitting ? '発行中...' : 'トークンを発行'}
                        </button>
                    </div>
                </form>
            </section>

            <section className={cardClass}>
                <h2 className="mb-3 text-sm font-bold text-[var(--ui-fg)]">発行済みトークン ({tokens.length})</h2>
                {tokens.length === 0 ? (
                    <p className="text-sm text-[var(--ui-muted-fg)]">まだトークンは発行されていません。</p>
                ) : (
                    <div className="overflow-x-auto">
                        <table data-testid="pat-list" className="w-full border-collapse text-left text-xs">
                            <thead>
                                <tr className="border-b border-[var(--ui-border)] text-[var(--ui-muted-fg)]">
                                    <th className="py-2 pr-3 font-semibold">名前</th>
                                    <th className="py-2 pr-3 font-semibold">プレフィックス</th>
                                    <th className="py-2 pr-3 font-semibold">スコープ</th>
                                    <th className="py-2 pr-3 font-semibold">状態</th>
                                    <th className="py-2 pr-3 font-semibold">最終利用</th>
                                    <th className="py-2 text-right font-semibold" />
                                </tr>
                            </thead>
                            <tbody className="divide-y divide-[var(--ui-border)]">
                                {tokens.map((tok) => {
                                    const revoked = Boolean(tok.revoked_at);
                                    const expired = Boolean(tok.expires_at && Date.parse(tok.expires_at) <= Date.now());
                                    return (
                                        <tr key={tok.id} data-testid={`pat-row-${tok.id}`}>
                                            <td className="py-2.5 pr-3 font-semibold text-[var(--ui-fg)]">
                                                {tok.name}
                                            </td>
                                            <td className="py-2.5 pr-3 font-mono text-[var(--ui-muted-fg)]">
                                                ctxm_{tok.token_prefix}_••••
                                            </td>
                                            <td className="py-2.5 pr-3">
                                                <div className="flex flex-wrap gap-1">
                                                    {(tok.scopes ?? []).map((s) => (
                                                        <span
                                                            key={s}
                                                            className="rounded bg-[var(--ui-secondary)] px-1.5 py-0.5 font-mono text-[11px]"
                                                        >
                                                            {s}
                                                        </span>
                                                    ))}
                                                </div>
                                            </td>
                                            <td className="py-2.5 pr-3">
                                                {revoked ? (
                                                    <span className="text-[var(--ui-destructive)]">失効済</span>
                                                ) : expired ? (
                                                    <span className="text-amber-600">期限切れ</span>
                                                ) : (
                                                    <span className="text-emerald-600">有効</span>
                                                )}
                                            </td>
                                            <td className="py-2.5 pr-3 font-mono text-[var(--ui-muted-fg)]">
                                                {tok.last_used_at
                                                    ? new Date(tok.last_used_at).toLocaleString('ja-JP')
                                                    : '未使用'}
                                            </td>
                                            <td className="py-2.5 text-right">
                                                {!revoked && (
                                                    <button
                                                        type="button"
                                                        data-testid={`pat-revoke-${tok.id}`}
                                                        onClick={() => void handleRevoke(tok.id)}
                                                        className={dangerButton}
                                                    >
                                                        失効
                                                    </button>
                                                )}
                                            </td>
                                        </tr>
                                    );
                                })}
                            </tbody>
                        </table>
                    </div>
                )}
            </section>
        </AppLayout>
    );
}
