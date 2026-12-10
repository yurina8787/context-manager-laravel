import { Head, Link, router, useHttp } from '@inertiajs/react';
import { type SubmitEvent, useState } from 'react';

import { errorClass, inputClass, primaryButton } from '../../components/ui';
import GuestLayout from '../../layouts/GuestLayout';
import { createPasskey, type Credential, messageOf } from '../../lib/passkeys';

interface Props {
    inviteToken: string;
    invite: { email: string; requiresCode: boolean } | null;
    registrationMode: 'invite_only' | 'open_signup';
}

type ChallengeForm = { name: string; email: string; invite_token: string; verification_code: string };

export default function Register({ inviteToken, invite, registrationMode }: Props) {
    const [error, setError] = useState<string | null>(null);
    const challenge = useHttp<ChallengeForm, { publicKey: PublicKeyCredentialCreationOptionsJSON }>({
        name: '',
        email: invite?.email ?? '',
        invite_token: inviteToken,
        verification_code: '',
    });
    const verify = useHttp<Credential, { redirect: string }>({});

    async function register(event: SubmitEvent) {
        event.preventDefault();
        setError(null);
        try {
            const options = await challenge.post('/passkeys/register/challenge');
            if (!options) {
                return; // 422: the field errors are on challenge.errors
            }
            const credential = await createPasskey(options);
            verify.transform(() => credential);
            const result = await verify.post('/passkeys/register/verify');
            router.visit(result.redirect);
        } catch (e) {
            setError(messageOf(e));
        }
    }

    return (
        <GuestLayout title="アカウント登録">
            <Head title="アカウント登録" />
            {!invite && registrationMode === 'invite_only' && !inviteToken && (
                <p className="mb-3 text-sm text-gray-600">
                    現在は招待制です。招待 URL からアクセスするか、招待トークンを入力してください。
                </p>
            )}
            <form onSubmit={register} className="flex flex-col gap-3">
                <input
                    data-testid="name"
                    placeholder="名前"
                    className={inputClass}
                    value={challenge.data.name}
                    onChange={(e) => challenge.setData('name', e.target.value)}
                />
                {challenge.errors.name && <p className={errorClass}>{challenge.errors.name}</p>}
                <input
                    data-testid="email"
                    type="email"
                    placeholder="メールアドレス"
                    className={inputClass}
                    value={challenge.data.email}
                    readOnly={Boolean(invite)}
                    onChange={(e) => challenge.setData('email', e.target.value)}
                />
                {challenge.errors.email && <p className={errorClass}>{challenge.errors.email}</p>}
                {!invite && (
                    <input
                        data-testid="invite-token"
                        placeholder="招待トークン（自由登録のときは空）"
                        className={inputClass}
                        value={challenge.data.invite_token}
                        onChange={(e) => challenge.setData('invite_token', e.target.value)}
                    />
                )}
                {(invite?.requiresCode || (!invite && challenge.data.invite_token !== '')) && (
                    <input
                        data-testid="verification-code"
                        inputMode="numeric"
                        maxLength={6}
                        placeholder="確認コード（6 桁・ある場合）"
                        className={inputClass}
                        value={challenge.data.verification_code}
                        onChange={(e) => challenge.setData('verification_code', e.target.value)}
                    />
                )}
                <button
                    data-testid="register"
                    type="submit"
                    className={primaryButton}
                    disabled={challenge.processing || verify.processing}
                >
                    パスキーを作成して登録
                </button>
            </form>
            {error && (
                <p data-testid="error" role="alert" className="mt-3 text-sm text-red-700">
                    {error}
                </p>
            )}
            <p className="mt-4 text-sm text-gray-600">
                <Link href="/login" className="underline">
                    ログインへ戻る
                </Link>
            </p>
        </GuestLayout>
    );
}
