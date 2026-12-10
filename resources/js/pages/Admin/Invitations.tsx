import { Head, router, useHttp } from '@inertiajs/react';
import { useState } from 'react';

import CopyBlock from '../../components/CopyBlock';
import { cardClass, dangerButton, errorClass, inputClass, primaryButton, secondaryButton } from '../../components/ui';
import AdminLayout from '../../layouts/AdminLayout';
import { messageOf } from '../../lib/passkeys';
import type { Disclosure, Project } from '../../types';

type Invitation = {
    id: number;
    email: string;
    system_role: string;
    require_approval: boolean;
    expires_at: string;
    state: 'pending' | 'used' | 'revoked' | 'expired';
};

interface Props {
    invitations: Invitation[];
    projects: Project[];
}

type Form = {
    email: string;
    system_role: string;
    project_id: number | null;
    project_role: string | null;
    require_approval: boolean;
    with_code: boolean;
};

const states = { pending: '有効', used: '使用済み', revoked: '失効', expired: '期限切れ' };

export default function Invitations({ invitations, projects }: Props) {
    const [issued, setIssued] = useState<Disclosure | null>(null);
    const [error, setError] = useState<string | null>(null);
    const resendRequest = useHttp<Record<string, never>, Disclosure>({});
    const form = useHttp<Form, Disclosure>({
        email: '',
        system_role: 'member',
        project_id: null,
        project_role: null,
        require_approval: false,
        with_code: false,
    });

    async function issue() {
        setError(null);
        try {
            const result = await form.post('/admin/invitations');
            if (!result) {
                return;
            }
            setIssued(result);
            form.setData('email', '');
            router.reload({ only: ['invitations'] });
        } catch (e) {
            setError(messageOf(e));
        }
    }

    async function resend(id: number) {
        setError(null);
        try {
            const result = await resendRequest.post(`/admin/invitations/${id}/resend`);
            if (result) {
                setIssued(result);
                router.reload({ only: ['invitations'] });
            }
        } catch (e) {
            setError(messageOf(e));
        }
    }

    return (
        <AdminLayout title="招待管理" subtitle={`直近 ${invitations.length} 件`}>
            <Head title="招待" />
            {issued && <CopyBlock title="招待を発行しました" disclosure={issued} onClose={() => setIssued(null)} />}

            <form
                className={`${cardClass} shrink-0 !p-4`}
                onSubmit={(e) => {
                    e.preventDefault();
                    void issue();
                }}
            >
                <div className="grid gap-2.5 md:grid-cols-[minmax(180px,1.4fr)_120px_minmax(160px,1fr)_auto]">
                    <input
                        data-testid="invite-email"
                        type="email"
                        placeholder="招待するメールアドレス"
                        className={inputClass}
                        value={form.data.email}
                        onChange={(e) => form.setData('email', e.target.value)}
                    />
                    <select
                        className={inputClass}
                        value={form.data.system_role}
                        onChange={(e) => form.setData('system_role', e.target.value)}
                    >
                        <option value="member">member</option>
                        <option value="admin">admin</option>
                    </select>
                    <div className="flex gap-2">
                        <select
                            className={inputClass}
                            value={form.data.project_id ?? ''}
                            onChange={(e) => {
                                const id = e.target.value === '' ? null : Number(e.target.value);
                                form.setData((data) => ({
                                    ...data,
                                    project_id: id,
                                    project_role: id ? 'viewer' : null,
                                }));
                            }}
                        >
                            <option value="">プロジェクトに追加しない</option>
                            {projects.map((project) => (
                                <option key={project.id} value={project.id}>
                                    {project.name}
                                </option>
                            ))}
                        </select>
                        {form.data.project_id && (
                            <select
                                className={inputClass}
                                value={form.data.project_role ?? 'viewer'}
                                onChange={(e) => form.setData('project_role', e.target.value)}
                            >
                                <option>owner</option>
                                <option>editor</option>
                                <option>viewer</option>
                            </select>
                        )}
                    </div>
                    <button
                        type="submit"
                        data-testid="issue-invite"
                        className={primaryButton}
                        disabled={form.processing}
                    >
                        招待 URL を発行
                    </button>
                </div>

                <div className="mt-2.5 flex flex-wrap items-center gap-4 text-xs text-[var(--ui-muted-fg)]">
                    <label className="flex items-center gap-1.5">
                        <input
                            type="checkbox"
                            data-testid="with-code"
                            checked={form.data.with_code}
                            onChange={(e) => form.setData('with_code', e.target.checked)}
                        />
                        6 桁の確認コードを付ける（なりすまし対策）
                    </label>
                    <label className="flex items-center gap-1.5">
                        <input
                            type="checkbox"
                            data-testid="require-approval"
                            checked={form.data.require_approval}
                            onChange={(e) => form.setData('require_approval', e.target.checked)}
                        />
                        登録後に管理者の承認を必要にする
                    </label>
                </div>
                {form.errors.email && <p className={`${errorClass} mt-1.5`}>{form.errors.email}</p>}
                {error && (
                    <p role="alert" data-testid="error" className={`${errorClass} mt-1.5`}>
                        {error}
                    </p>
                )}
            </form>

            <section className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-[var(--ui-radius)] border border-[var(--ui-border)] bg-[var(--ui-card)]">
                <div data-testid="admin-table-scroll" className="min-h-0 flex-1 overflow-auto">
                    <table
                        className="atlas-sticky-table w-full border-collapse text-left text-[13px]"
                        data-testid="invitations"
                    >
                        <thead>
                            <tr>
                                <th className="px-3 py-2 text-xs font-semibold">メール</th>
                                <th className="px-3 py-2 text-xs font-semibold">役割</th>
                                <th className="px-3 py-2 text-xs font-semibold">状態</th>
                                <th className="px-3 py-2 text-xs font-semibold">期限</th>
                                <th className="px-3 py-2 text-xs font-semibold">操作</th>
                            </tr>
                        </thead>
                        <tbody>
                            {invitations.map((invitation) => (
                                <tr key={invitation.id} className="border-t border-[var(--ui-border)]">
                                    <td className="px-3 py-2 font-medium">{invitation.email}</td>
                                    <td className="px-3 py-2 font-mono text-xs">{invitation.system_role}</td>
                                    <td className="px-3 py-2">{states[invitation.state]}</td>
                                    <td className="px-3 py-2 tabular-nums text-[var(--ui-muted-fg)]">
                                        {new Date(invitation.expires_at).toLocaleString()}
                                    </td>
                                    <td className="flex gap-1.5 px-3 py-1.5">
                                        {invitation.state !== 'used' && invitation.state !== 'revoked' && (
                                            <>
                                                <button
                                                    type="button"
                                                    className={`${secondaryButton} !px-2.5 !py-1 !text-xs`}
                                                    onClick={() => void resend(invitation.id)}
                                                >
                                                    再発行
                                                </button>
                                                <button
                                                    type="button"
                                                    className={`${dangerButton} !px-2.5 !py-1 !text-xs`}
                                                    onClick={() => router.delete(`/admin/invitations/${invitation.id}`)}
                                                >
                                                    失効
                                                </button>
                                            </>
                                        )}
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </div>
            </section>
        </AdminLayout>
    );
}
