import { Head, Link, router, useForm } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import { cardClass, dangerButton, errorClass, inputClass, primaryButton, secondaryButton } from '../../components/ui';
import AdminLayout from '../../layouts/AdminLayout';
import { ACCENT_PRESETS } from '../../lib/theme';
import type { AdminProject, ProjectMember } from '../../types';

type UserOption = {
    id: number;
    name: string;
    email: string;
    status: string;
    system_role: string;
};

interface Props {
    projects: AdminProject[];
    membersByProject: Record<string, ProjectMember[]>;
    users: UserOption[];
    gitExportRootConfigured: boolean;
}

const ROLES = ['owner', 'editor', 'viewer'] as const;

export default function AdminProjects({ projects, membersByProject, users, gitExportRootConfigured }: Props) {
    const [selectedSlug, setSelectedSlug] = useState<string | null>(() => projects[0]?.slug ?? null);
    const [search, setSearch] = useState('');

    useEffect(() => {
        if (selectedSlug && projects.some((p) => p.slug === selectedSlug)) {
            return;
        }
        setSelectedSlug(projects[0]?.slug ?? null);
    }, [projects, selectedSlug]);

    const selected = selectedSlug ? (projects.find((p) => p.slug === selectedSlug) ?? null) : null;
    const selectedMembers = selected ? (membersByProject[String(selected.id)] ?? []) : [];

    const createForm = useForm({
        name: '',
        description: '',
        accent_color: '#3b82f6',
    });

    const editForm = useForm({
        name: selected?.name ?? '',
        description: selected?.description ?? '',
        accent_color: selected?.accent_color ?? '#3b82f6',
    });

    const syncForm = useForm({
        git_export_path: selected?.git_export_path ?? '',
        git_branch: selected?.git_branch ?? '',
    });

    const addMemberForm = useForm({
        email: '',
        role: 'viewer',
    });

    useEffect(() => {
        if (!selected) {
            return;
        }
        editForm.setData({
            name: selected.name,
            description: selected.description ?? '',
            accent_color: selected.accent_color || '#3b82f6',
        });
        syncForm.setData({
            git_export_path: selected.git_export_path ?? '',
            git_branch: selected.git_branch ?? '',
        });
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [
        selected?.id,
        selected?.name,
        selected?.description,
        selected?.accent_color,
        selected?.git_export_path,
        selected?.git_branch,
    ]);

    const filteredProjects = projects.filter((p) => {
        const q = search.trim().toLowerCase();
        if (!q) {
            return true;
        }
        return (
            p.name.toLowerCase().includes(q) ||
            p.slug.toLowerCase().includes(q) ||
            (p.description ?? '').toLowerCase().includes(q)
        );
    });

    const activeUsers = users.filter((u) => u.status === 'active');

    return (
        <AdminLayout
            title="プロジェクト管理"
            subtitle={`全 ${projects.length} 件`}
            actions={
                <input
                    type="search"
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    placeholder="プロジェクトを検索..."
                    className="w-52 rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2.5 py-1 text-xs text-[var(--ui-fg)] focus:border-[var(--project-accent)] focus:outline-none"
                />
            }
        >
            <Head title="プロジェクト管理" />

            {/* Create Project Strip */}
            <form
                data-testid="admin-create-project-form"
                className={`${cardClass} shrink-0 !p-3.5`}
                onSubmit={(e) => {
                    e.preventDefault();
                    createForm.post('/projects', {
                        onSuccess: () => createForm.reset('name', 'description'),
                    });
                }}
            >
                <div className="flex flex-wrap items-end gap-2.5">
                    <div className="min-w-[180px] flex-1">
                        <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                            新規プロジェクト名
                        </label>
                        <input
                            data-testid="admin-new-project-name"
                            required
                            value={createForm.data.name}
                            onChange={(e) => createForm.setData('name', e.target.value)}
                            placeholder="例: Billing Platform"
                            className={inputClass}
                        />
                    </div>
                    <div className="min-w-[180px] flex-1">
                        <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">説明</label>
                        <input
                            value={createForm.data.description}
                            onChange={(e) => createForm.setData('description', e.target.value)}
                            placeholder="概要（任意）"
                            className={inputClass}
                        />
                    </div>
                    <div>
                        <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                            ベースカラー
                        </label>
                        <div className="flex items-center gap-1.5 rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2 py-1">
                            {ACCENT_PRESETS.map((preset) => (
                                <button
                                    key={preset.hex}
                                    type="button"
                                    title={preset.name}
                                    aria-checked={createForm.data.accent_color.toLowerCase() === preset.hex}
                                    onClick={() => createForm.setData('accent_color', preset.hex)}
                                    className="h-4 w-4 rounded-full border-2 transition-transform duration-150 hover:scale-110"
                                    style={{
                                        backgroundColor: preset.hex,
                                        borderColor:
                                            createForm.data.accent_color.toLowerCase() === preset.hex
                                                ? 'var(--ui-fg)'
                                                : 'transparent',
                                    }}
                                />
                            ))}
                            <input
                                type="color"
                                aria-label="任意 HEX カラー"
                                value={createForm.data.accent_color}
                                onChange={(e) => createForm.setData('accent_color', e.target.value)}
                                className="h-5 w-6 cursor-pointer border-0 bg-transparent p-0"
                            />
                        </div>
                    </div>
                    <button
                        type="submit"
                        data-testid="admin-create-project-submit"
                        disabled={createForm.processing}
                        className={primaryButton}
                    >
                        作成
                    </button>
                </div>
                {(createForm.errors.name || createForm.errors.accent_color) && (
                    <p className={`${errorClass} mt-1.5`}>{createForm.errors.name ?? createForm.errors.accent_color}</p>
                )}
            </form>

            {/* Split Fixed-Viewport Area: Left Project Table + Right Selected Project Editor */}
            <div className="grid min-h-0 flex-1 gap-4 lg:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]">
                <section className="flex min-h-0 flex-col overflow-hidden rounded-[var(--ui-radius)] border border-[var(--ui-border)] bg-[var(--ui-card)]">
                    <div data-testid="admin-table-scroll" className="min-h-0 flex-1 overflow-auto">
                        <table
                            data-testid="admin-projects-table"
                            className="atlas-sticky-table w-full border-collapse text-left text-[13px]"
                        >
                            <thead>
                                <tr>
                                    <th className="px-3 py-2 text-xs font-semibold">プロジェクト</th>
                                    <th className="px-3 py-2 text-xs font-semibold">スラッグ</th>
                                    <th className="px-3 py-2 text-xs font-semibold">メンバー</th>
                                    <th className="px-3 py-2 text-xs font-semibold">Git 同期</th>
                                    <th className="px-3 py-2 text-xs font-semibold" />
                                </tr>
                            </thead>
                            <tbody>
                                {filteredProjects.map((proj) => {
                                    const isSelected = proj.slug === selected?.slug;
                                    const memberCount = (membersByProject[String(proj.id)] ?? []).length;
                                    return (
                                        <tr
                                            key={proj.id}
                                            data-testid={`admin-project-row-${proj.slug}`}
                                            onClick={() => setSelectedSlug(proj.slug)}
                                            className={`cursor-pointer border-t border-[var(--ui-border)] transition-colors duration-150 ${
                                                isSelected
                                                    ? 'bg-[var(--ui-secondary)]'
                                                    : 'hover:bg-[var(--ui-secondary)]/60'
                                            }`}
                                        >
                                            <td className="px-3 py-2">
                                                <div className="flex items-center gap-2">
                                                    <span
                                                        className="inline-block h-3 w-3 shrink-0 rounded-full"
                                                        style={{ backgroundColor: proj.accent_color }}
                                                    />
                                                    <span className="font-semibold text-[var(--ui-fg)]">
                                                        {proj.name}
                                                    </span>
                                                </div>
                                            </td>
                                            <td className="px-3 py-2 font-mono text-xs text-[var(--ui-muted-fg)]">
                                                {proj.slug}
                                            </td>
                                            <td className="px-3 py-2 tabular-nums">{memberCount} 名</td>
                                            <td className="px-3 py-2 text-xs">
                                                {proj.git_export_path ? (
                                                    <span className="rounded bg-[var(--ui-success-surface)] px-1.5 py-0.5 font-medium text-[var(--ui-success)]">
                                                        設定済み
                                                    </span>
                                                ) : (
                                                    <span className="text-[var(--ui-muted-fg)]">未設定</span>
                                                )}
                                            </td>
                                            <td className="px-3 py-2 text-right">
                                                <Link
                                                    href={`/projects/${proj.slug}`}
                                                    onClick={(e) => e.stopPropagation()}
                                                    className="text-xs font-medium text-[var(--project-accent)] underline"
                                                >
                                                    開く
                                                </Link>
                                            </td>
                                        </tr>
                                    );
                                })}
                            </tbody>
                        </table>
                    </div>
                </section>

                {/* Right Detail Panel (internally scrollable) */}
                <section className="flex min-h-0 flex-col overflow-y-auto rounded-[var(--ui-radius)] border border-[var(--ui-border)] bg-[var(--ui-card)] p-4">
                    {!selected ? (
                        <p className="text-sm text-[var(--ui-muted-fg)]">
                            左の一覧からプロジェクトを選択してください。
                        </p>
                    ) : (
                        <div className="flex flex-col gap-5">
                            {/* General & Accent Color */}
                            <form
                                className="flex flex-col gap-2.5 border-b border-[var(--ui-border)] pb-4"
                                onSubmit={(e) => {
                                    e.preventDefault();
                                    editForm.patch(`/projects/${selected.slug}`, { preserveScroll: true });
                                }}
                            >
                                <div className="flex items-center justify-between">
                                    <h2 className="text-sm font-bold text-[var(--ui-fg)]">
                                        基本設定・ベースカラー ({selected.slug})
                                    </h2>
                                    <Link
                                        href={`/projects/${selected.slug}`}
                                        data-testid="open-selected-project"
                                        className="text-xs font-medium text-[var(--project-accent)] underline"
                                    >
                                        ワークスペースを開く →
                                    </Link>
                                </div>
                                <input
                                    data-testid="admin-project-name-input"
                                    value={editForm.data.name}
                                    onChange={(e) => editForm.setData('name', e.target.value)}
                                    className={inputClass}
                                />
                                <input
                                    value={editForm.data.description}
                                    onChange={(e) => editForm.setData('description', e.target.value)}
                                    placeholder="説明"
                                    className={inputClass}
                                />
                                <div className="flex flex-wrap items-center gap-2">
                                    <div className="flex items-center gap-1.5 rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2 py-1">
                                        {ACCENT_PRESETS.map((preset) => (
                                            <button
                                                key={preset.hex}
                                                type="button"
                                                data-testid={`accent-preset-${preset.hex.slice(1)}`}
                                                title={preset.name}
                                                onClick={() => editForm.setData('accent_color', preset.hex)}
                                                className="h-4 w-4 rounded-full border-2"
                                                style={{
                                                    backgroundColor: preset.hex,
                                                    borderColor:
                                                        editForm.data.accent_color.toLowerCase() === preset.hex
                                                            ? 'var(--ui-fg)'
                                                            : 'transparent',
                                                }}
                                            />
                                        ))}
                                    </div>
                                    <input
                                        type="color"
                                        value={editForm.data.accent_color}
                                        onChange={(e) => editForm.setData('accent_color', e.target.value)}
                                        className="h-7 w-8 cursor-pointer border-0 bg-transparent p-0"
                                    />
                                    <input
                                        data-testid="admin-project-accent-input"
                                        value={editForm.data.accent_color}
                                        onChange={(e) => editForm.setData('accent_color', e.target.value)}
                                        className="w-28 rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2 py-1 font-mono text-xs text-[var(--ui-fg)]"
                                    />
                                    <button
                                        type="submit"
                                        data-testid="admin-project-save"
                                        disabled={editForm.processing}
                                        className={primaryButton}
                                    >
                                        保存
                                    </button>
                                    {editForm.recentlySuccessful && (
                                        <span
                                            data-testid="admin-project-saved"
                                            className="text-xs text-[var(--ui-success)]"
                                        >
                                            保存しました
                                        </span>
                                    )}
                                </div>
                                {(editForm.errors.name || editForm.errors.accent_color) && (
                                    <p className={errorClass}>{editForm.errors.name ?? editForm.errors.accent_color}</p>
                                )}
                            </form>

                            {/* Admin-only Git Sync Config */}
                            <form
                                className="flex flex-col gap-2.5 border-b border-[var(--ui-border)] pb-4"
                                onSubmit={(e) => {
                                    e.preventDefault();
                                    syncForm.patch(`/admin/projects/${selected.slug}/git-sync`, {
                                        preserveScroll: true,
                                    });
                                }}
                            >
                                <h3 className="text-sm font-bold text-[var(--ui-fg)]">Git 同期設定（管理者専用）</h3>
                                {!gitExportRootConfigured && (
                                    <div
                                        data-testid="git-root-unconfigured-notice"
                                        className="rounded-md border border-[var(--ui-warning)]/50 bg-[var(--ui-warning-surface)] px-3 py-2 text-xs text-[var(--ui-warning)]"
                                    >
                                        サーバー環境変数 <code className="font-mono">GIT_EXPORT_ROOT</code>{' '}
                                        が未設定のため、新しいエクスポートパスの設定はセキュリティ保護により拒否されます（空文字で解除のみ可）。
                                    </div>
                                )}
                                <div>
                                    <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                                        エクスポート先絶対パス（GIT_EXPORT_ROOT 配下）
                                    </label>
                                    <input
                                        data-testid="admin-git-export-path"
                                        value={syncForm.data.git_export_path}
                                        onChange={(e) => syncForm.setData('git_export_path', e.target.value)}
                                        placeholder="/srv/exports/my-repo"
                                        className={`${inputClass} font-mono text-xs`}
                                    />
                                    {syncForm.errors.git_export_path && (
                                        <p className={`${errorClass} mt-1`}>{syncForm.errors.git_export_path}</p>
                                    )}
                                </div>
                                <div>
                                    <label className="mb-1 block text-xs font-semibold text-[var(--ui-muted-fg)]">
                                        対象ブランチ（任意）
                                    </label>
                                    <input
                                        data-testid="admin-git-branch"
                                        value={syncForm.data.git_branch}
                                        onChange={(e) => syncForm.setData('git_branch', e.target.value)}
                                        placeholder="main"
                                        className={`${inputClass} font-mono text-xs`}
                                    />
                                    {syncForm.errors.git_branch && (
                                        <p className={`${errorClass} mt-1`}>{syncForm.errors.git_branch}</p>
                                    )}
                                </div>
                                <div className="flex items-center gap-2">
                                    <button
                                        type="submit"
                                        data-testid="admin-git-sync-save"
                                        disabled={syncForm.processing}
                                        className={secondaryButton}
                                    >
                                        Git 同期設定を保存
                                    </button>
                                    {syncForm.recentlySuccessful && (
                                        <span className="text-xs text-[var(--ui-success)]">更新しました</span>
                                    )}
                                </div>
                            </form>

                            {/* Project Members */}
                            <div className="flex flex-col gap-2.5">
                                <h3 className="text-sm font-bold text-[var(--ui-fg)]">
                                    メンバー割当 ({selectedMembers.length})
                                </h3>
                                <ul className="divide-y divide-[var(--ui-border)] rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)]">
                                    {selectedMembers.map((member) => (
                                        <li
                                            key={member.id}
                                            className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-xs"
                                        >
                                            <div className="min-w-0">
                                                <div className="font-semibold text-[var(--ui-fg)]">{member.name}</div>
                                                <div className="truncate text-[var(--ui-muted-fg)]">{member.email}</div>
                                            </div>
                                            <div className="flex items-center gap-1.5">
                                                <select
                                                    value={member.role}
                                                    onChange={(e) =>
                                                        router.patch(
                                                            `/projects/${selected.slug}/members/${member.id}`,
                                                            { role: e.target.value },
                                                            { preserveScroll: true },
                                                        )
                                                    }
                                                    className="rounded border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-1 text-xs"
                                                >
                                                    {ROLES.map((r) => (
                                                        <option key={r} value={r}>
                                                            {r}
                                                        </option>
                                                    ))}
                                                </select>
                                                <button
                                                    type="button"
                                                    onClick={() =>
                                                        router.delete(
                                                            `/projects/${selected.slug}/members/${member.id}`,
                                                            { preserveScroll: true },
                                                        )
                                                    }
                                                    className={`${dangerButton} !px-2 !py-1 !text-xs`}
                                                >
                                                    外す
                                                </button>
                                            </div>
                                        </li>
                                    ))}
                                </ul>

                                <form
                                    className="flex flex-wrap items-center gap-2"
                                    onSubmit={(e) => {
                                        e.preventDefault();
                                        addMemberForm.post(`/projects/${selected.slug}/members`, {
                                            preserveScroll: true,
                                            onSuccess: () => addMemberForm.reset('email'),
                                        });
                                    }}
                                >
                                    <select
                                        value={addMemberForm.data.email}
                                        onChange={(e) => addMemberForm.setData('email', e.target.value)}
                                        className="min-w-[180px] flex-1 rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2.5 py-1.5 text-xs text-[var(--ui-fg)]"
                                    >
                                        <option value="">追加するユーザーを選択...</option>
                                        {activeUsers.map((u) => (
                                            <option key={u.id} value={u.email}>
                                                {u.name} ({u.email})
                                            </option>
                                        ))}
                                    </select>
                                    <select
                                        value={addMemberForm.data.role}
                                        onChange={(e) => addMemberForm.setData('role', e.target.value)}
                                        className="rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2 py-1.5 text-xs text-[var(--ui-fg)]"
                                    >
                                        {ROLES.map((r) => (
                                            <option key={r} value={r}>
                                                {r}
                                            </option>
                                        ))}
                                    </select>
                                    <button
                                        type="submit"
                                        disabled={addMemberForm.processing || !addMemberForm.data.email}
                                        className={secondaryButton}
                                    >
                                        追加
                                    </button>
                                </form>
                                {(addMemberForm.errors.email || addMemberForm.errors.role) && (
                                    <p className={errorClass}>
                                        {addMemberForm.errors.email ?? addMemberForm.errors.role}
                                    </p>
                                )}
                            </div>
                        </div>
                    )}
                </section>
            </div>
        </AdminLayout>
    );
}
