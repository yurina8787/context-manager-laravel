import type { ReactNode } from 'react';

export default function GuestLayout({ title, children }: { title: string; children: ReactNode }) {
    return (
        <div className="flex min-h-screen items-center justify-center bg-gray-50 px-4 text-gray-900">
            <main className="w-full max-w-sm rounded-lg border border-gray-200 bg-white p-6 shadow-sm">
                <h1 className="mb-4 text-xl font-semibold">{title}</h1>
                {children}
            </main>
        </div>
    );
}
