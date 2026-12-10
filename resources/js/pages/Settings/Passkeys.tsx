import { Head, router, useForm, useHttp, usePage } from '@inertiajs/react';
import { useState } from 'react';

import { cardClass, dangerButton, errorClass, inputClass, primaryButton, secondaryButton } from '../../components/ui';
import AppLayout from '../../layouts/AppLayout';
import { createPasskey, type Credential, messageOf } from '../../lib/passkeys';

type Passkey = { id: number; name: string; created_at: string; last_used_at: string | null };

interface Props {
    passkeys: Passkey[];
}

export default function Passkeys({ passkeys }: Props) {
    const [error, setError] = useState<string | null>(null);
    const errors = usePage().props.errors as Record<string, string> | undefined;
    const challenge = useHttp<{ name: string }, { publicKey: PublicKeyCredentialCreationOptionsJSON }>({ name: '' });
    const verify = useHttp<Credential, unknown>({});
    const rename = useForm({ name: '' });
    const [editing, setEditing] = useState<number | null>(null);

    async function add() {
        setError(null);
        try {
            const options = await challenge.post('/settings/passkeys/challenge');
            if (!options) {
                return;
            }
            const credential = await createPasskey(options);
            verify.transform(() => credential);
            await verify.post('/settings/passkeys');
            challenge.setData('name', '');
            router.reload({ only: ['passkeys'] });
        } catch (e) {
            setError(messageOf(e));
        }
    }

    return (
        <AppLayout title="パスキー">
            <Head title="パスキー" />
            <section className={cardClass}>
                <h2 className="mb-3 font-medium">登録済みのパスキー</h2>
                <ul className="divide-y divide-gray-100" data-testid="passkeys">
                    {passkeys.map((passkey) => (
                        <li key={passkey.id} className="flex flex-wrap items-center gap-3 py-2 text-sm">
                            {editing === passkey.id ? (
                                <form
                                    className="flex gap-2"
                                    onSubmit={(e) => {
                                        e.preventDefault();
                                        rename.patch(`/settings/passkeys/${passkey.id}`, {
                                            onSuccess: () => setEditing(null),
                                        });
                                    }}
                                >
                                    <input
                                        className={inputClass}
                                        value={rename.data.name}
                                        onChange={(e) => rename.setData('name', e.target.value)}
                                    />
                                    <button type="submit" className={secondaryButton}>
                                        保存
                                    </button>
                                </form>
                            ) : (
                                <span data-testid="passkey-name" className="font-medium">
                                    {passkey.name}
                                </span>
                            )}
                            <span className="text-gray-500">
                                最終利用:{' '}
                                {passkey.last_used_at ? new Date(passkey.last_used_at).toLocaleString() : '未使用'}
                            </span>
                            <span className="ml-auto flex gap-2">
                                <button
                                    type="button"
                                    className={secondaryButton}
                                    onClick={() => {
                                        rename.setData('name', passkey.name);
                                        setEditing(passkey.id);
                                    }}
                                >
                                    名前を変更
                                </button>
                                <button
                                    type="button"
                                    data-testid="delete-passkey"
                                    className={dangerButton}
                                    onClick={() =>
                                        router.delete(`/settings/passkeys/${passkey.id}`, { preserveScroll: true })
                                    }
                                >
                                    削除
                                </button>
                            </span>
                        </li>
                    ))}
                </ul>
                {errors?.passkey && (
                    <p data-testid="passkey-error" role="alert" className={`${errorClass} mt-2`}>
                        {errors.passkey}
                    </p>
                )}
            </section>

            <form
                className={`${cardClass} mt-6 flex max-w-md flex-col gap-3`}
                onSubmit={(e) => {
                    e.preventDefault();
                    void add();
                }}
            >
                <h2 className="font-medium">パスキーを追加</h2>
                <p className="text-sm text-gray-600">端末をなくしたときに備えて、複数の端末で登録しておきましょう。</p>
                <input
                    data-testid="new-passkey-name"
                    placeholder="名前（例: MacBook Touch ID）"
                    className={inputClass}
                    value={challenge.data.name}
                    onChange={(e) => challenge.setData('name', e.target.value)}
                />
                {challenge.errors.name && <p className={errorClass}>{challenge.errors.name}</p>}
                <button
                    type="submit"
                    data-testid="add-passkey"
                    className={primaryButton}
                    disabled={challenge.processing || verify.processing}
                >
                    追加する
                </button>
                {error && (
                    <p data-testid="error" role="alert" className={errorClass}>
                        {error}
                    </p>
                )}
            </form>
        </AppLayout>
    );
}
