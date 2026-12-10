import { Head, router, useForm } from '@inertiajs/react';

import { cardClass, dangerButton, errorClass, inputClass, primaryButton, secondaryButton } from '../../components/ui';
import AppLayout from '../../layouts/AppLayout';
import type { Project } from '../../types';

type Member = { id: number; user_id: number; name: string; email: string; role: string };

interface Props {
    project: Project;
    members: Member[];
    can: { manage: boolean; manageMembers: boolean; editContent: boolean };
}

const roles = ['owner', 'editor', 'viewer'];

export default function Show({ project, members, can }: Props) {
    const add = useForm({ email: '', role: 'viewer' });
    const rename = useForm({
        name: project.name,
        description: project.description ?? '',
        accent_color: project.accent_color,
    });
    const base = `/projects/${project.slug}`;

    return (
        <AppLayout title={project.name}>
            <Head title={project.name} />
            <p className="mb-4 text-sm text-gray-600">{project.description}</p>
            <p className="mb-4 text-xs text-gray-500">
                {can.editContent ? '文書の編集ができます。' : '閲覧のみできます。'}
            </p>

            <section className={cardClass}>
                <h2 className="mb-3 font-medium">メンバー</h2>
                <ul className="divide-y divide-gray-100" data-testid="members">
                    {members.map((member) => (
                        <li key={member.id} className="flex flex-wrap items-center gap-3 py-2 text-sm">
                            <span className="min-w-40">{member.name}</span>
                            <span className="text-gray-500">{member.email}</span>
                            {can.manageMembers ? (
                                <>
                                    <select
                                        className="ml-auto rounded-md border border-gray-300 px-2 py-1 text-sm"
                                        value={member.role}
                                        onChange={(e) =>
                                            router.patch(`${base}/members/${member.id}`, { role: e.target.value })
                                        }
                                    >
                                        {roles.map((role) => (
                                            <option key={role}>{role}</option>
                                        ))}
                                    </select>
                                    <button
                                        type="button"
                                        className={dangerButton}
                                        onClick={() => router.delete(`${base}/members/${member.id}`)}
                                    >
                                        外す
                                    </button>
                                </>
                            ) : (
                                <span className="ml-auto text-gray-600">{member.role}</span>
                            )}
                        </li>
                    ))}
                </ul>
                {can.manageMembers && (
                    <form
                        className="mt-4 flex flex-wrap items-start gap-2"
                        onSubmit={(e) => {
                            e.preventDefault();
                            add.post(`${base}/members`, { onSuccess: () => add.reset('email') });
                        }}
                    >
                        <input
                            placeholder="追加するユーザーのメール"
                            className={`${inputClass} max-w-64`}
                            value={add.data.email}
                            onChange={(e) => add.setData('email', e.target.value)}
                        />
                        <select
                            className="rounded-md border border-gray-300 px-2 py-1.5 text-sm"
                            value={add.data.role}
                            onChange={(e) => add.setData('role', e.target.value)}
                        >
                            {roles.map((role) => (
                                <option key={role}>{role}</option>
                            ))}
                        </select>
                        <button type="submit" className={secondaryButton} disabled={add.processing}>
                            追加
                        </button>
                        {(add.errors.email || add.errors.role) && (
                            <p className={errorClass}>{add.errors.email ?? add.errors.role}</p>
                        )}
                    </form>
                )}
            </section>

            {can.manage && (
                <form
                    className={`${cardClass} mt-6 flex max-w-md flex-col gap-3`}
                    onSubmit={(e) => {
                        e.preventDefault();
                        rename.patch(base);
                    }}
                >
                    <h2 className="font-medium">プロジェクト設定</h2>
                    <input
                        className={inputClass}
                        value={rename.data.name}
                        onChange={(e) => rename.setData('name', e.target.value)}
                    />
                    <input
                        className={inputClass}
                        value={rename.data.description}
                        onChange={(e) => rename.setData('description', e.target.value)}
                    />
                    <input
                        type="color"
                        value={rename.data.accent_color}
                        onChange={(e) => rename.setData('accent_color', e.target.value)}
                    />
                    <button type="submit" className={primaryButton} disabled={rename.processing}>
                        保存
                    </button>
                </form>
            )}
        </AppLayout>
    );
}
