import { Head, router } from '@inertiajs/react';
import type { ReactNode } from 'react';

import WorkspaceLayout from '../../layouts/WorkspaceLayout';

export default function Settings({ registrationMode }: { registrationMode: string }) {
    return (
        <>
            <Head title="Admin settings" />
            <div className="flex flex-col gap-3 p-3">
                <div>
                    registration_mode: <code data-testid="registration-mode">{registrationMode}</code>
                </div>
                <button
                    type="button"
                    data-testid="toggle-open"
                    className="w-fit rounded border border-gray-300 px-3 py-1 hover:bg-gray-50"
                    onClick={() => router.patch('/admin/settings', { registration_mode: 'open_signup' })}
                >
                    Legit admin: switch to open_signup
                </button>
            </div>
        </>
    );
}

Settings.layout = (page: ReactNode) => <WorkspaceLayout>{page}</WorkspaceLayout>;
