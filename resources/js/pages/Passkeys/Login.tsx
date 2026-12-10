import { Head, Link, router, useHttp } from '@inertiajs/react';
import { useState } from 'react';

import { primaryButton } from '../../components/ui';
import GuestLayout from '../../layouts/GuestLayout';
import { type Credential, getPasskey, messageOf } from '../../lib/passkeys';

interface Props {
    notice: string;
}

export default function Login({ notice }: Props) {
    const [error, setError] = useState<string | null>(null);
    const challenge = useHttp<Record<string, never>, { publicKey: PublicKeyCredentialRequestOptionsJSON }>({});
    const verify = useHttp<Credential, { redirect: string }>({});

    async function signIn() {
        setError(null);
        try {
            const options = await challenge.post('/passkeys/login/challenge');
            const credential = await getPasskey(options);
            verify.transform(() => credential);
            const result = await verify.post('/passkeys/login/verify');
            router.visit(result.redirect);
        } catch (e) {
            setError(messageOf(e));
        }
    }

    return (
        <GuestLayout title="ログイン">
            <Head title="ログイン" />
            {notice === 'pending' && (
                <p data-testid="pending-notice" className="mb-3 rounded-md bg-amber-50 p-3 text-sm text-amber-900">
                    登録を受け付けました。管理者が承認するとログインできます。
                </p>
            )}
            <p className="mb-4 text-sm text-gray-600">パスワードはありません。登録したパスキーでログインします。</p>
            <button
                type="button"
                data-testid="login"
                className={`${primaryButton} w-full`}
                disabled={challenge.processing || verify.processing}
                onClick={signIn}
            >
                パスキーでログイン
            </button>
            {error && (
                <p data-testid="error" role="alert" className="mt-3 text-sm text-red-700">
                    {error}
                </p>
            )}
            <p className="mt-4 text-sm text-gray-600">
                <Link href="/register" className="underline">
                    新規登録・招待を受ける
                </Link>
            </p>
        </GuestLayout>
    );
}
