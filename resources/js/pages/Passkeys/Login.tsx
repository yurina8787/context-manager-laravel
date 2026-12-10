import { Head, router, useHttp } from '@inertiajs/react';
import { useState } from 'react';

import { type Credential, getPasskey, messageOf, recordTimings } from '../../lib/passkeys';

interface Redirect {
    redirect: string;
}

export default function Login() {
    const [error, setError] = useState<string | null>(null);
    const challenge = useHttp<Record<string, never>, { publicKey: PublicKeyCredentialRequestOptionsJSON }>({});
    const verify = useHttp<Credential, Redirect>({});

    async function signIn() {
        setError(null);
        try {
            const t0 = performance.now();
            const options = await challenge.post('/passkeys/login/challenge');
            const t1 = performance.now();
            const assertion = await getPasskey(options);
            const t2 = performance.now();
            verify.transform(() => assertion);
            const result = await verify.post('/passkeys/login/verify');
            const t3 = performance.now();
            recordTimings('login', { challengeMs: t1 - t0, authenticatorMs: t2 - t1, verifyMs: t3 - t2 });
            router.visit(result.redirect);
        } catch (e) {
            setError(messageOf(e));
        }
    }

    return (
        <>
            <Head title="Sign in" />
            <main className="mx-auto max-w-sm p-8">
                <h1 className="mb-4 text-xl font-semibold">Sign in</h1>
                <button
                    data-testid="login"
                    className="rounded-md bg-gray-900 px-3 py-1.5 text-sm text-white"
                    disabled={challenge.processing || verify.processing}
                    onClick={signIn}
                >
                    Sign in with a passkey
                </button>
                {error && (
                    <p data-testid="error" role="alert" className="mt-3 text-sm text-red-700">
                        {error}
                    </p>
                )}
            </main>
        </>
    );
}
