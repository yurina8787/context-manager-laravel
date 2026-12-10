import { Head } from '@inertiajs/react';

import { cardClass } from '../../components/ui';
import AppLayout from '../../layouts/AppLayout';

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
    return (
        <AppLayout title="監査ログ">
            <Head title="監査ログ" />
            <section className={`${cardClass} overflow-x-auto`}>
                <p className="mb-3 text-sm text-gray-600">追記専用です。直近 200 件を表示します。</p>
                <table className="w-full text-left text-sm" data-testid="audit-logs">
                    <thead className="text-xs text-gray-500">
                        <tr>
                            <th className="py-1">日時</th>
                            <th>実行者</th>
                            <th>操作</th>
                            <th>対象</th>
                            <th>詳細</th>
                        </tr>
                    </thead>
                    <tbody>
                        {logs.map((log) => (
                            <tr key={log.id} className="border-t border-gray-100 align-top">
                                <td className="py-2 whitespace-nowrap">{new Date(log.created_at).toLocaleString()}</td>
                                <td>{log.actor ?? 'システム / CLI'}</td>
                                <td className="font-mono text-xs">{log.action}</td>
                                <td>
                                    {log.target_type} #{log.target_id}
                                </td>
                                <td className="font-mono text-xs break-all">{JSON.stringify(log.metadata)}</td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            </section>
        </AppLayout>
    );
}
