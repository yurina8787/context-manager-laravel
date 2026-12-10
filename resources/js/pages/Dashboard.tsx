import { Head, router, usePage } from '@inertiajs/react';

interface Props {
    user: { id: number; name: string; email: string; role: string };
}

export default function Dashboard({ user }: Props) {
    const { props } = usePage<{ status: string | null }>();

    return (
        <>
            <Head title="Dashboard" />
            <main className="mx-auto max-w-sm p-8">
                <h1 className="text-xl font-semibold">Dashboard</h1>
                <p data-testid="whoami" className="mt-2 text-sm">
                    {user.name} &lt;{user.email}&gt; ({user.role})
                </p>
                {props.status && <p>{props.status}</p>}
                <button
                    data-testid="logout"
                    className="mt-4 rounded-md border border-gray-300 px-3 py-1.5 text-sm"
                    onClick={() => router.post('/logout')}
                >
                    Sign out
                </button>
            </main>
        </>
    );
}
