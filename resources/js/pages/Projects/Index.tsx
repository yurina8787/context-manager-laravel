import { Head, Link, useForm } from '@inertiajs/react';

import { cardClass, errorClass, inputClass, primaryButton } from '../../components/ui';
import AppLayout from '../../layouts/AppLayout';
import type { Project } from '../../types';

type Summary = Project & { role: string };

interface Props {
    projects: Summary[];
    canCreate: boolean;
}

export default function Index({ projects, canCreate }: Props) {
    const form = useForm({ name: '', description: '' });

    return (
        <AppLayout title="プロジェクト">
            <Head title="プロジェクト" />
            {projects.length === 0 ? (
                <p data-testid="no-projects" className="text-sm text-gray-600">
                    参加しているプロジェクトはまだありません。
                </p>
            ) : (
                <ul className="grid gap-3 sm:grid-cols-2" data-testid="project-list">
                    {projects.map((project) => (
                        <li
                            key={project.id}
                            className={cardClass}
                            style={{ borderTop: `4px solid ${project.accent_color}` }}
                        >
                            <Link href={`/projects/${project.slug}`} className="font-medium underline">
                                {project.name}
                            </Link>
                            <p className="mt-1 text-sm text-gray-600">{project.description}</p>
                            <p className="mt-2 text-xs text-gray-500">あなたの役割: {project.role}</p>
                        </li>
                    ))}
                </ul>
            )}
            {canCreate && (
                <form
                    className={`${cardClass} mt-6 flex max-w-md flex-col gap-3`}
                    onSubmit={(e) => {
                        e.preventDefault();
                        form.post('/projects', { onSuccess: () => form.reset() });
                    }}
                >
                    <h2 className="font-medium">プロジェクトを作成</h2>
                    <input
                        data-testid="project-name"
                        placeholder="プロジェクト名"
                        className={inputClass}
                        value={form.data.name}
                        onChange={(e) => form.setData('name', e.target.value)}
                    />
                    {form.errors.name && <p className={errorClass}>{form.errors.name}</p>}
                    <input
                        placeholder="説明（任意）"
                        className={inputClass}
                        value={form.data.description}
                        onChange={(e) => form.setData('description', e.target.value)}
                    />
                    <button
                        type="submit"
                        data-testid="create-project"
                        className={primaryButton}
                        disabled={form.processing}
                    >
                        作成
                    </button>
                </form>
            )}
        </AppLayout>
    );
}
