import { Head, router, useHttp } from '@inertiajs/react';
import { useState } from 'react';

import { primaryButton } from '../../components/ui';
import GuestLayout from '../../layouts/GuestLayout';
import { createPasskey, type Credential, messageOf } from '../../lib/passkeys';

interface Props {
    token: string;
    valid: boolean;
    name: string;
}

export default function Recover({ token, valid, name }: Props) {
    const [error, setError] = useState<string | null>(null);
    const challenge = useHttp<{ token: string }, { publicKey: PublicKeyCredentialCreationOptionsJSON }>({ token });
    const verify = useHttp<Credential, { redirect: string }>({});

    async function recover() {
        setError(null);
        try {
            const options = await challenge.post('/passkeys/recover/challenge');
            if (!options) {
                return;
            }
            const credential = await createPasskey(options);
            verify.transform(() => credential);
            const result = await verify.post('/passkeys/recover/verify');
            router.visit(result.redirect);
        } catch (e) {
            setError(messageOf(e));
        }
    }

    return (
        <GuestLayout title="パスキーの再登録">
            <Head title="パスキーの再登録" />
            {valid ? (
                <>
                    <p className="mb-4 text-sm text-gray-600">
                        {name} さんのパスキーを再登録します。完了すると、これまでのパスキーはすべて無効になります。
                    </p>
                    <button
                        type="button"
                        data-testid="recover"
                        className={`${primaryButton} w-full`}
                        disabled={challenge.processing || verify.processing}
                        onClick={recover}
                    >
                        新しいパスキーを登録
                    </button>
                </>
            ) : (
                <p data-testid="invalid-link" className="text-sm text-red-700">
                    このリンクは無効か、期限切れです。管理者に新しいリンクを依頼してください。
                </p>
            )}
            {error && (
                <p data-testid="error" role="alert" className="mt-3 text-sm text-red-700">
                    {error}
                </p>
            )}
        </GuestLayout>
    );
}
