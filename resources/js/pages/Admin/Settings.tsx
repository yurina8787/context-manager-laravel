import { Head, useForm } from '@inertiajs/react';

import { cardClass, primaryButton } from '../../components/ui';
import AdminLayout from '../../layouts/AdminLayout';

interface Props {
    registrationMode: 'invite_only' | 'open_signup';
}

export default function Settings({ registrationMode }: Props) {
    const form = useForm({ registration_mode: registrationMode });

    return (
        <AdminLayout title="登録設定">
            <Head title="登録設定" />
            <div className="min-h-0 flex-1 overflow-y-auto">
                <form
                    className={`${cardClass} max-w-xl`}
                    onSubmit={(e) => {
                        e.preventDefault();
                        form.patch('/admin/settings');
                    }}
                >
                    <h2 className="mb-1 text-base font-semibold text-[var(--ui-fg)]">アカウント登録の方式</h2>
                    <p className="mb-4 text-sm text-[var(--ui-muted-fg)]">
                        自由登録で作られたユーザーは「承認待ち」になり、管理者が承認するまで何も使えません。
                    </p>
                    <label className="mb-2.5 flex cursor-pointer items-center gap-2.5 rounded-lg border border-[var(--ui-border)] bg-[var(--ui-bg)] p-3 text-sm">
                        <input
                            type="radio"
                            data-testid="mode-invite-only"
                            name="mode"
                            checked={form.data.registration_mode === 'invite_only'}
                            onChange={() => form.setData('registration_mode', 'invite_only')}
                        />
                        <span>招待制（初期設定）</span>
                    </label>
                    <label className="mb-4 flex cursor-pointer items-center gap-2.5 rounded-lg border border-[var(--ui-border)] bg-[var(--ui-bg)] p-3 text-sm">
                        <input
                            type="radio"
                            data-testid="mode-open-signup"
                            name="mode"
                            checked={form.data.registration_mode === 'open_signup'}
                            onChange={() => form.setData('registration_mode', 'open_signup')}
                        />
                        <span>自由登録（管理者の承認が必要）</span>
                    </label>
                    <div className="flex items-center gap-3">
                        <button
                            type="submit"
                            data-testid="save-settings"
                            className={primaryButton}
                            disabled={form.processing}
                        >
                            保存
                        </button>
                        {form.recentlySuccessful && (
                            <span data-testid="saved" className="text-sm text-[var(--ui-success)]">
                                保存しました
                            </span>
                        )}
                    </div>
                </form>
            </div>
        </AdminLayout>
    );
}
