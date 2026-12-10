import { Head, Link, useForm } from '@inertiajs/react';

import { cardClass, errorClass, inputClass, primaryButton } from '../../components/ui';
import AppLayout from '../../layouts/AppLayout';
import { ACCENT_PRESETS } from '../../lib/theme';
import type { ProjectSummary } from '../../types';

interface Props {
    projects: ProjectSummary[];
    canCreate: boolean;
}

export default function Index({ projects, canCreate }: Props) {
    const form = useForm({ name: '', description: '', accent_color: '#3b82f6' });

    return (
        <AppLayout title="プロジェクト">
            <Head title="プロジェクト" />
            {projects.length === 0 ? (
                <p data-testid="no-projects" className="text-sm text-[var(--ui-muted-fg)]">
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
                            <div className="flex items-center justify-between gap-2">
                                <Link
                                    href={`/projects/${project.slug}`}
                                    className="font-semibold text-[var(--ui-fg)] underline decoration-[var(--ui-border)] hover:decoration-[var(--project-accent)]"
                                >
                                    {project.name}
                                </Link>
                                <span
                                    className="h-3 w-3 shrink-0 rounded-full"
                                    style={{ backgroundColor: project.accent_color }}
                                />
                            </div>
                            <p className="mt-1 text-sm text-[var(--ui-muted-fg)]">{project.description}</p>
                            <p className="mt-2 text-xs text-[var(--ui-muted-fg)]">あなたの役割: {project.role}</p>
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
                    <h2 className="font-semibold text-[var(--ui-fg)]">プロジェクトを作成</h2>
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
                    <div className="flex items-center gap-2">
                        <span className="text-xs text-[var(--ui-muted-fg)]">ベースカラー:</span>
                        <div className="flex items-center gap-1.5">
                            {ACCENT_PRESETS.slice(0, 6).map((preset) => (
                                <button
                                    key={preset.hex}
                                    type="button"
                                    onClick={() => form.setData('accent_color', preset.hex)}
                                    className="h-4 w-4 rounded-full border-2"
                                    style={{
                                        backgroundColor: preset.hex,
                                        borderColor:
                                            form.data.accent_color.toLowerCase() === preset.hex
                                                ? 'var(--ui-fg)'
                                                : 'transparent',
                                    }}
                                />
                            ))}
                        </div>
                    </div>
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
