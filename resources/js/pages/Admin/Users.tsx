import { Head, router, useHttp, usePage } from '@inertiajs/react';
import { useState } from 'react';

import CopyBlock from '../../components/CopyBlock';
import { cardClass, dangerButton, errorClass, primaryButton, secondaryButton } from '../../components/ui';
import AppLayout from '../../layouts/AppLayout';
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

    return (
        <AppLayout title="ユーザー">
            <Head title="ユーザー" />
            {issued && (
                <CopyBlock
                    title="パスキー再登録リンクを発行しました"
                    disclosure={issued}
                    onClose={() => setIssued(null)}
                />
            )}
            {(errors?.system_role || errors?.status || error) && (
                <p role="alert" data-testid="error" className={`${errorClass} my-3`}>
                    {errors?.system_role ?? errors?.status ?? error}
                </p>
            )}
            <section className={`${cardClass} mt-4`}>
                <table className="w-full text-left text-sm" data-testid="users">
                    <thead className="text-xs text-gray-500">
                        <tr>
                            <th className="py-1">名前</th>
                            <th>メール</th>
                            <th>役割</th>
                            <th>状態</th>
                            <th />
                        </tr>
                    </thead>
                    <tbody>
                        {users.map((user) => (
                            <tr key={user.id} className="border-t border-gray-100" data-testid={`user-${user.email}`}>
                                <td className="py-2">{user.name}</td>
                                <td>{user.email}</td>
                                <td>{user.system_role}</td>
                                <td>{statusLabels[user.status]}</td>
                                <td className="flex flex-wrap gap-2 py-1">
                                    {user.status === 'pending' && (
                                        <button
                                            type="button"
                                            data-testid="approve"
                                            className={primaryButton}
                                            onClick={() => update(user, { status: 'active' })}
                                        >
                                            承認
                                        </button>
                                    )}
                                    {user.status === 'active' && (
                                        <button
                                            type="button"
                                            className={dangerButton}
                                            onClick={() => update(user, { status: 'suspended' })}
                                        >
                                            停止
                                        </button>
                                    )}
                                    {user.status === 'suspended' && (
                                        <button
                                            type="button"
                                            className={secondaryButton}
                                            onClick={() => update(user, { status: 'active' })}
                                        >
                                            再開
                                        </button>
                                    )}
                                    {user.status === 'active' && (
                                        <button
                                            type="button"
                                            className={secondaryButton}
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
                                            className={secondaryButton}
                                            onClick={() => void issueRecovery(user)}
                                        >
                                            再登録リンク
                                        </button>
                                    )}
                                    {user.id === auth.user?.id && (
                                        <span className="self-center text-xs text-gray-500">（あなた）</span>
                                    )}
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            </section>
        </AppLayout>
    );
}
