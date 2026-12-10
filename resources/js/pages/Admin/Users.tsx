import { Head, router, useHttp, usePage } from '@inertiajs/react';
import { useState } from 'react';

import CopyBlock from '../../components/CopyBlock';
import { dangerButton, errorClass, primaryButton, secondaryButton } from '../../components/ui';
import AdminLayout from '../../layouts/AdminLayout';
import { messageOf } from '../../lib/passkeys';
import type { Disclosure, SharedProps, User } from '../../types';

interface Props {
    users: User[];
}

const statusLabels = { active: '有効', pending: '承認待ち', suspended: '停止中' };

export default function Users({ users }: Props) {
    const { auth } = usePage<SharedProps>().props;
    const errors = usePage().props.errors as Record<string, string> | undefined;
    const [issued, setIssued] = useState<Disclosure | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [search, setSearch] = useState('');
    const recovery = useHttp<Record<string, never>, Disclosure>({});

    const update = (user: User, change: Record<string, string>) =>
        router.patch(`/admin/users/${user.id}`, change, { preserveScroll: true });

    async function issueRecovery(user: User) {
        setError(null);
        try {
            const result = await recovery.post(`/admin/users/${user.id}/passkey-recovery`);
            if (result) {
                setIssued(result);
            }
        } catch (e) {
            setError(messageOf(e));
        }
    }

    const filtered = users.filter((u) => {
        const q = search.trim().toLowerCase();
        if (!q) {
            return true;
        }
        return u.name.toLowerCase().includes(q) || u.email.toLowerCase().includes(q);
    });

    return (
        <AdminLayout
            title="メンバー管理"
            subtitle={`全 ${users.length} 名`}
            actions={
                <input
                    type="search"
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    placeholder="名前・メールで検索..."
                    className="w-52 rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2.5 py-1 text-xs text-[var(--ui-fg)] focus:border-[var(--project-accent)] focus:outline-none"
                />
            }
        >
            <Head title="ユーザー" />
            {issued && (
                <CopyBlock
                    title="パスキー再登録リンクを発行しました"
                    disclosure={issued}
                    onClose={() => setIssued(null)}
                />
            )}
            {(errors?.system_role || errors?.status || error) && (
                <p role="alert" data-testid="error" className={`${errorClass} shrink-0`}>
                    {errors?.system_role ?? errors?.status ?? error}
                </p>
            )}
            <section className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-[var(--ui-radius)] border border-[var(--ui-border)] bg-[var(--ui-card)]">
                <div data-testid="admin-table-scroll" className="min-h-0 flex-1 overflow-auto">
                    <table
                        className="atlas-sticky-table w-full border-collapse text-left text-[13px]"
                        data-testid="users"
                    >
                        <thead>
                            <tr>
                                <th className="px-3 py-2 text-xs font-semibold">名前</th>
                                <th className="px-3 py-2 text-xs font-semibold">メール</th>
                                <th className="px-3 py-2 text-xs font-semibold">役割</th>
                                <th className="px-3 py-2 text-xs font-semibold">状態</th>
                                <th className="px-3 py-2 text-xs font-semibold">操作</th>
                            </tr>
                        </thead>
                        <tbody>
                            {filtered.map((user) => (
                                <tr
                                    key={user.id}
                                    className="border-t border-[var(--ui-border)]"
                                    data-testid={`user-${user.email}`}
                                >
                                    <td className="px-3 py-2 font-medium">{user.name}</td>
                                    <td className="px-3 py-2 text-[var(--ui-muted-fg)]">{user.email}</td>
                                    <td className="px-3 py-2 font-mono text-xs">{user.system_role}</td>
                                    <td className="px-3 py-2">
                                        <span
                                            className={`inline-block rounded px-2 py-0.5 text-xs font-semibold ${
                                                user.status === 'active'
                                                    ? 'bg-[var(--ui-success-surface)] text-[var(--ui-success)]'
                                                    : user.status === 'pending'
                                                      ? 'bg-[var(--ui-warning-surface)] text-[var(--ui-warning)]'
                                                      : 'bg-[var(--ui-destructive-surface)] text-[var(--ui-destructive)]'
                                            }`}
                                        >
                                            {statusLabels[user.status]}
                                        </span>
                                    </td>
                                    <td className="flex flex-wrap items-center gap-1.5 px-3 py-1.5">
                                        {user.status === 'pending' && (
                                            <button
                                                type="button"
                                                data-testid="approve"
                                                className={`${primaryButton} !px-2.5 !py-1 !text-xs`}
                                                onClick={() => update(user, { status: 'active' })}
                                            >
                                                承認
                                            </button>
                                        )}
                                        {user.status === 'active' && (
                                            <button
                                                type="button"
                                                className={`${dangerButton} !px-2.5 !py-1 !text-xs`}
                                                onClick={() => update(user, { status: 'suspended' })}
                                            >
                                                停止
                                            </button>
                                        )}
                                        {user.status === 'suspended' && (
                                            <button
                                                type="button"
                                                className={`${secondaryButton} !px-2.5 !py-1 !text-xs`}
                                                onClick={() => update(user, { status: 'active' })}
                                            >
                                                再開
                                            </button>
                                        )}
                                        {user.status === 'active' && (
                                            <button
                                                type="button"
                                                className={`${secondaryButton} !px-2.5 !py-1 !text-xs`}
                                                onClick={() =>
                                                    update(user, {
                                                        system_role: user.system_role === 'admin' ? 'member' : 'admin',
                                                    })
                                                }
                                            >
                                                {user.system_role === 'admin' ? 'member にする' : 'admin にする'}
                                            </button>
                                        )}
                                        {user.status === 'active' && (
                                            <button
                                                type="button"
                                                data-testid="issue-recovery"
                                                className={`${secondaryButton} !px-2.5 !py-1 !text-xs`}
                                                onClick={() => void issueRecovery(user)}
                                            >
                                                再登録リンク
                                            </button>
                                        )}
                                        {user.id === auth.user?.id && (
                                            <span className="text-xs text-[var(--ui-muted-fg)]">（あなた）</span>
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
