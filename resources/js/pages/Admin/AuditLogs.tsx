import { Head } from '@inertiajs/react';
import { useState } from 'react';

import AdminLayout from '../../layouts/AdminLayout';

type Log = {
    id: number;
    actor: string | null;
    action: string;
    target_type: string;
    target_id: string;
    metadata: Record<string, unknown>;
    created_at: string;
};

interface Props {
    logs: Log[];
}

export default function AuditLogs({ logs }: Props) {
    const [search, setSearch] = useState('');

    const filtered = logs.filter((log) => {
        const q = search.trim().toLowerCase();
        if (!q) {
            return true;
        }
        return (
            log.action.toLowerCase().includes(q) ||
            (log.actor ?? '').toLowerCase().includes(q) ||
            log.target_type.toLowerCase().includes(q) ||
            JSON.stringify(log.metadata).toLowerCase().includes(q)
        );
    });

    return (
        <AdminLayout
            title="監査ログ"
            subtitle={`追記専用 ・ ${filtered.length} / ${logs.length} 件表示`}
            actions={
                <input
                    type="search"
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    placeholder="操作・実行者で絞り込み..."
                    className="w-56 rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2.5 py-1 text-xs text-[var(--ui-fg)] focus:border-[var(--project-accent)] focus:outline-none"
                />
            }
        >
            <Head title="監査ログ" />
            <section className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-[var(--ui-radius)] border border-[var(--ui-border)] bg-[var(--ui-card)]">
                <div data-testid="admin-table-scroll" className="min-h-0 flex-1 overflow-auto">
                    <table
                        className="atlas-sticky-table w-full border-collapse text-left text-[13px]"
                        data-testid="audit-logs"
                    >
                        <thead>
                            <tr>
                                <th className="px-3 py-2 text-xs font-semibold">日時</th>
                                <th className="px-3 py-2 text-xs font-semibold">実行者</th>
                                <th className="px-3 py-2 text-xs font-semibold">操作</th>
                                <th className="px-3 py-2 text-xs font-semibold">対象</th>
                                <th className="px-3 py-2 text-xs font-semibold">詳細</th>
                            </tr>
                        </thead>
                        <tbody>
                            {filtered.map((log) => (
                                <tr key={log.id} className="border-t border-[var(--ui-border)] align-top">
                                    <td className="px-3 py-2 whitespace-nowrap tabular-nums text-[var(--ui-muted-fg)]">
                                        {new Date(log.created_at).toLocaleString()}
                                    </td>
                                    <td className="px-3 py-2 whitespace-nowrap">{log.actor ?? 'システム / CLI'}</td>
                                    <td className="px-3 py-2 font-mono text-xs text-[var(--project-accent)]">
                                        {log.action}
                                    </td>
                                    <td className="px-3 py-2 whitespace-nowrap font-mono text-xs">
                                        {log.target_type} #{log.target_id}
                                    </td>
                                    <td className="px-3 py-2 font-mono text-xs break-all text-[var(--ui-muted-fg)]">
                                        {JSON.stringify(log.metadata)}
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
