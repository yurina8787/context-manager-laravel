import { Link, router, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import type { SharedProps } from '../types';

const navLink = 'rounded-md px-2 py-1 text-sm text-gray-700 hover:bg-gray-100';

export default function AppLayout({ title, children }: { title: string; children: ReactNode }) {
    const { auth, name } = usePage<SharedProps>().props;

    return (
        <div className="min-h-screen bg-gray-50 text-gray-900">
            <header className="border-b border-gray-200 bg-white">
                <nav className="mx-auto flex max-w-5xl flex-wrap items-center gap-2 px-4 py-3">
                    <span className="mr-4 font-semibold">{name}</span>
                    <Link href="/projects" className={navLink}>
                        プロジェクト
                    </Link>
                    <Link href="/settings/passkeys" className={navLink}>
                        パスキー
                    </Link>
                    {auth.permissions.admin && (
                        <>
                            <Link href="/admin/invitations" className={navLink}>
                                招待
                            </Link>
                            <Link href="/admin/users" className={navLink}>
                                ユーザー
                            </Link>
                            <Link href="/admin/settings" className={navLink}>
                                登録設定
                            </Link>
                            <Link href="/admin/audit-logs" className={navLink}>
                                監査ログ
                            </Link>
                        </>
                    )}
                    <span className="ml-auto text-sm text-gray-500" data-testid="current-user">
                        {auth.user?.email}
                    </span>
                    <button
                        type="button"
                        data-testid="logout"
                        className={navLink}
                        onClick={() => router.post('/logout')}
                    >
                        ログアウト
                    </button>
                </nav>
            </header>
            <main className="mx-auto max-w-5xl px-4 py-6">
                <h1 className="mb-4 text-xl font-semibold">{title}</h1>
                {children}
            </main>
        </div>
    );
}
