import { Head, useForm } from '@inertiajs/react';

import { cardClass, primaryButton } from '../../components/ui';
import AppLayout from '../../layouts/AppLayout';

interface Props {
    registrationMode: 'invite_only' | 'open_signup';
}

export default function Settings({ registrationMode }: Props) {
    const form = useForm({ registration_mode: registrationMode });

    return (
        <AppLayout title="登録設定">
            <Head title="登録設定" />
            <form
                className={`${cardClass} max-w-lg`}
                onSubmit={(e) => {
                    e.preventDefault();
                    form.patch('/admin/settings');
                }}
            >
                <h2 className="mb-1 font-medium">アカウント登録の方式</h2>
                <p className="mb-3 text-sm text-gray-600">
                    自由登録で作られたユーザーは「承認待ち」になり、管理者が承認するまで何も使えません。
                </p>
                <label className="mb-2 flex items-center gap-2 text-sm">
                    <input
                        type="radio"
                        data-testid="mode-invite-only"
                        name="mode"
                        checked={form.data.registration_mode === 'invite_only'}
                        onChange={() => form.setData('registration_mode', 'invite_only')}
                    />
                    招待制（初期設定）
                </label>
                <label className="mb-4 flex items-center gap-2 text-sm">
                    <input
                        type="radio"
                        data-testid="mode-open-signup"
                        name="mode"
                        checked={form.data.registration_mode === 'open_signup'}
                        onChange={() => form.setData('registration_mode', 'open_signup')}
                    />
                    自由登録（管理者の承認が必要）
                </label>
                <button type="submit" data-testid="save-settings" className={primaryButton} disabled={form.processing}>
                    保存
                </button>
                {form.recentlySuccessful && (
                    <span data-testid="saved" className="ml-3 text-sm text-green-700">
                        保存しました
                    </span>
                )}
            </form>
        </AppLayout>
    );
}
