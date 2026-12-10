import { Head, router, useHttp } from '@inertiajs/react';
import { useState } from 'react';

import { createPasskey, type Credential, messageOf, recordTimings } from '../../lib/passkeys';

interface Props {
    inviteToken: string;
}

interface Redirect {
    redirect: string;
}

export default function Register({ inviteToken }: Props) {
    const [error, setError] = useState<string | null>(null);
    const challenge = useHttp<
        { name: string; email: string; invite_token: string },
        { publicKey: PublicKeyCredentialCreationOptionsJSON }
    >({
        name: '',
        email: '',
        invite_token: inviteToken,
    });
    const verify = useHttp<Credential, Redirect>({});

    async function register(event: React.FormEvent) {
        event.preventDefault();
        setError(null);
        try {
            const t0 = performance.now();
            const options = await challenge.post('/passkeys/register/challenge');
            if (!options) {
                return; // 422: field errors are on challenge.errors
            }
            const t1 = performance.now();
            const credential = await createPasskey(options);
            const t2 = performance.now();
            verify.transform(() => credential);
            const result = await verify.post('/passkeys/register/verify');
            const t3 = performance.now();
            recordTimings('register', { challengeMs: t1 - t0, authenticatorMs: t2 - t1, verifyMs: t3 - t2 });
            router.visit(result.redirect);
        } catch (e) {
            setError(messageOf(e));
        }
    }

    return (
        <>
            <Head title="Create account" />
            <main className="mx-auto max-w-sm p-8">
                <h1 className="mb-4 text-xl font-semibold">Create your account</h1>
                <form onSubmit={register} className="flex flex-col gap-3">
                    <input
                        data-testid="name"
                        placeholder="Name"
                        className="rounded-md border border-gray-300 px-3 py-1.5 text-sm"
                        value={challenge.data.name}
                        onChange={(e) => challenge.setData('name', e.target.value)}
                    />
                    <input
                        data-testid="email"
                        type="email"
                        placeholder="Email"
                        className="rounded-md border border-gray-300 px-3 py-1.5 text-sm"
                        value={challenge.data.email}
                        onChange={(e) => challenge.setData('email', e.target.value)}
                    />
                    <input
                        data-testid="invite"
                        placeholder="Invitation token"
                        className="rounded-md border border-gray-300 px-3 py-1.5 text-sm"
                        value={challenge.data.invite_token}
                        onChange={(e) => challenge.setData('invite_token', e.target.value)}
                    />
                    {challenge.errors.email && <p className="text-sm text-red-700">{challenge.errors.email}</p>}
                    <button
                        data-testid="register"
                        type="submit"
                        className="rounded-md bg-gray-900 px-3 py-1.5 text-sm text-white"
                        disabled={challenge.processing || verify.processing}
                    >
                        Create a passkey
                    </button>
                </form>
                {error && (
                    <p data-testid="error" role="alert" className="mt-3 text-sm text-red-700">
                        {error}
                    </p>
                )}
            </main>
        </>
    );
}
