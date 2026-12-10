import { Link, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import TopNav from '../components/TopNav';

const adminTabs = [
    { href: '/admin/projects', label: 'プロジェクト', testId: 'admin-tab-projects' },
    { href: '/admin/users', label: 'メンバー', testId: 'admin-tab-users' },
    { href: '/admin/invitations', label: '招待', testId: 'admin-tab-invitations' },
    { href: '/admin/settings', label: '登録設定', testId: 'admin-tab-settings' },
    { href: '/admin/audit-logs', label: '監査ログ', testId: 'admin-tab-audit-logs' },
] as const;

export default function AdminLayout({
    title,
    subtitle,
    actions,
    children,
}: {
    title: string;
    subtitle?: string;
    actions?: ReactNode;
    children: ReactNode;
}) {
    const pageUrl = usePage().url.split('?')[0];

    return (
        <div
            data-testid="admin-fixed-viewport"
            className="flex h-dvh flex-col overflow-hidden bg-[var(--ui-bg)] text-[var(--ui-fg)]"
        >
            <TopNav />
            <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-[var(--ui-border)] bg-[var(--ui-card)] px-4 py-2">
                <div className="flex min-w-0 flex-wrap items-center gap-3">
                    <h1 className="text-base font-bold tracking-tight text-[var(--ui-fg)]">{title}</h1>
                    <nav
                        aria-label="管理画面タブ"
                        className="inline-flex max-w-full items-center gap-0.5 overflow-x-auto rounded-lg border border-[var(--ui-border)] bg-[var(--ui-muted)] p-0.5"
                    >
                        {adminTabs.map((tab) => {
                            const active = pageUrl === tab.href;
                            return (
                                <Link
                                    key={tab.href}
                                    href={tab.href}
                                    data-testid={tab.testId}
                                    aria-current={active ? 'page' : undefined}
                                    className={`rounded-md px-2.5 py-1 text-[13px] font-medium whitespace-nowrap transition-colors duration-150 ${
                                        active
                                            ? 'bg-[var(--ui-card)] text-[var(--ui-fg)] shadow-xs'
                                            : 'text-[var(--ui-muted-fg)] hover:text-[var(--ui-fg)]'
                                    }`}
                                >
                                    {tab.label}
                                </Link>
                            );
                        })}
                    </nav>
                </div>
                <div className="flex items-center gap-2">
                    {subtitle && <span className="text-xs text-[var(--ui-muted-fg)]">{subtitle}</span>}
                    {actions}
                </div>
            </div>
            <main
                data-testid="admin-scroll-body"
                className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4 lg:overflow-hidden"
            >
                {children}
            </main>
        </div>
    );
}
