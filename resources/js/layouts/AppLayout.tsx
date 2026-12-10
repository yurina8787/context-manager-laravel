import type { ReactNode } from 'react';

import TopNav from '../components/TopNav';

export default function AppLayout({ title, children }: { title: string; children: ReactNode }) {
    return (
        <div className="flex min-h-screen flex-col bg-[var(--ui-bg)] text-[var(--ui-fg)]">
            <TopNav />
            <main className="mx-auto w-full max-w-5xl flex-1 px-4 py-6">
                <h1 className="mb-4 text-xl font-bold tracking-tight text-[var(--ui-fg)]">{title}</h1>
                {children}
            </main>
        </div>
    );
}
