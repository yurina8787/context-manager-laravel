import { Link, router, usePage } from '@inertiajs/react';
import { type ReactNode, useEffect, useRef, useState } from 'react';

import { useTheme } from '../lib/theme';
import type { Project, ProjectSummary, SharedProps } from '../types';

interface TopNavProps {
    activeProject?: Project;
    projects?: ProjectSummary[];
    leftSlot?: ReactNode;
    rightSlot?: ReactNode;
    showAdminLinks?: boolean;
}

const navLinkClass =
    'rounded-md px-2.5 py-1 text-[13px] font-medium text-[var(--ui-muted-fg)] transition-colors duration-150 hover:bg-[var(--ui-secondary)] hover:text-[var(--ui-fg)] whitespace-nowrap';

export default function TopNav({ activeProject, projects, leftSlot, rightSlot, showAdminLinks = true }: TopNavProps) {
    const { auth, name } = usePage<SharedProps>().props;
    const { theme, toggleTheme } = useTheme();
    const [menuOpen, setMenuOpen] = useState(false);
    const [focusedIndex, setFocusedIndex] = useState(0);
    const menuRef = useRef<HTMLDivElement>(null);
    const triggerRef = useRef<HTMLButtonElement>(null);

    useEffect(() => {
        if (!menuOpen) {
            return;
        }
        const onPointerDown = (e: PointerEvent) => {
            if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
                setMenuOpen(false);
            }
        };
        const onKeyDown = (e: KeyboardEvent) => {
            if (e.key === 'Escape') {
                setMenuOpen(false);
                triggerRef.current?.focus();
            }
        };
        document.addEventListener('pointerdown', onPointerDown);
        document.addEventListener('keydown', onKeyDown);
        return () => {
            document.removeEventListener('pointerdown', onPointerDown);
            document.removeEventListener('keydown', onKeyDown);
        };
    }, [menuOpen]);

    const projectOptions = projects ?? [];

    function handleTriggerKeyDown(e: React.KeyboardEvent) {
        if (!projectOptions.length) {
            return;
        }
        if (e.key === 'ArrowDown' || e.key === 'Enter' || e.key === ' ') {
            if (!menuOpen) {
                e.preventDefault();
                const currentIdx = Math.max(
                    0,
                    projectOptions.findIndex((p) => p.slug === activeProject?.slug),
                );
                setFocusedIndex(currentIdx);
                setMenuOpen(true);
            }
        }
    }

    function handleListKeyDown(e: React.KeyboardEvent) {
        if (!projectOptions.length) {
            return;
        }
        if (e.key === 'ArrowDown') {
            e.preventDefault();
            setFocusedIndex((prev) => (prev + 1) % projectOptions.length);
        } else if (e.key === 'ArrowUp') {
            e.preventDefault();
            setFocusedIndex((prev) => (prev - 1 + projectOptions.length) % projectOptions.length);
        } else if (e.key === 'Enter') {
            e.preventDefault();
            const chosen = projectOptions[focusedIndex];
            if (chosen) {
                setMenuOpen(false);
                router.visit(`/projects/${chosen.slug}`);
            }
        }
    }

    return (
        <header
            className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-[var(--ui-border)] px-3.5 py-2"
            style={{
                borderTop: '3px solid var(--project-accent)',
                background: 'color-mix(in srgb, var(--ui-card) 92%, var(--project-accent) 8%)',
            }}
        >
            <div className="flex min-w-0 items-center gap-2.5">
                <Link href="/projects" className="flex shrink-0 items-center gap-2 text-[var(--ui-fg)] no-underline">
                    <span
                        className="grid h-6 w-6 shrink-0 place-items-center rounded-md text-white transition-colors duration-150"
                        style={{ backgroundColor: 'var(--project-accent)' }}
                        aria-hidden="true"
                    >
                        <svg width="14" height="14" viewBox="0 0 16 16" fill="none">
                            <rect x="2" y="2" width="5" height="5" rx="1.2" fill="currentColor" />
                            <rect x="9" y="2" width="5" height="5" rx="1.2" fill="currentColor" opacity="0.55" />
                            <rect x="2" y="9" width="12" height="5" rx="1.2" fill="currentColor" opacity="0.85" />
                        </svg>
                    </span>
                    <span className="text-[15px] font-bold tracking-tight whitespace-nowrap">
                        {name || 'Context Atlas'}
                    </span>
                </Link>

                {activeProject && (
                    <div ref={menuRef} className="relative">
                        <button
                            ref={triggerRef}
                            type="button"
                            data-testid="project-switcher-trigger"
                            aria-haspopup="listbox"
                            aria-expanded={menuOpen}
                            onClick={() => setMenuOpen((open) => !open)}
                            onKeyDown={handleTriggerKeyDown}
                            className="inline-flex max-w-[220px] items-center gap-2 rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2.5 py-1 text-[13px] font-medium text-[var(--ui-fg)] transition-colors duration-150 hover:border-[var(--project-accent)]"
                        >
                            <span
                                className="inline-block h-2.5 w-2.5 shrink-0 rounded-full"
                                style={{ backgroundColor: activeProject.accent_color || 'var(--project-accent)' }}
                            />
                            <span className="truncate">{activeProject.name}</span>
                            <svg
                                width="12"
                                height="12"
                                viewBox="0 0 16 16"
                                fill="none"
                                aria-hidden="true"
                                className="shrink-0 text-[var(--ui-muted-fg)]"
                            >
                                <path d="M4 6l4 4 4-4" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
                            </svg>
                        </button>

                        {menuOpen && (
                            <div
                                role="listbox"
                                aria-label="プロジェクト切替"
                                data-testid="project-switcher-popover"
                                onKeyDown={handleListKeyDown}
                                className="absolute top-[calc(100%+5px)] left-0 z-50 flex min-w-[240px] flex-col gap-0.5 rounded-lg border border-[var(--ui-border)] bg-[var(--ui-popover)] p-1.5 shadow-xl"
                            >
                                {projectOptions.map((item, idx) => {
                                    const selected = item.slug === activeProject.slug;
                                    return (
                                        <button
                                            key={item.id}
                                            type="button"
                                            role="option"
                                            aria-selected={selected}
                                            onMouseEnter={() => setFocusedIndex(idx)}
                                            onClick={() => {
                                                setMenuOpen(false);
                                                if (!selected) {
                                                    router.visit(`/projects/${item.slug}`);
                                                }
                                            }}
                                            className={`flex w-full items-center justify-between gap-2 rounded-md px-2.5 py-1.5 text-left text-[13px] text-[var(--ui-fg)] transition-colors duration-150 ${
                                                selected || idx === focusedIndex
                                                    ? 'bg-[var(--ui-secondary)]'
                                                    : 'bg-transparent hover:bg-[var(--ui-secondary)]'
                                            }`}
                                        >
                                            <span className="flex min-w-0 items-center gap-2">
                                                <span
                                                    className="inline-block h-2.5 w-2.5 shrink-0 rounded-full"
                                                    style={{ backgroundColor: item.accent_color }}
                                                />
                                                <span className="truncate font-medium">{item.name}</span>
                                            </span>
                                            <span className="shrink-0 text-xs text-[var(--ui-muted-fg)]">
                                                {item.role}
                                            </span>
                                        </button>
                                    );
                                })}
                                <div className="mt-1 border-t border-[var(--ui-border)] pt-1">
                                    <Link
                                        href="/projects"
                                        onClick={() => setMenuOpen(false)}
                                        className="block rounded-md px-2.5 py-1.5 text-xs font-medium text-[var(--ui-muted-fg)] hover:bg-[var(--ui-secondary)] hover:text-[var(--ui-fg)]"
                                    >
                                        すべてのプロジェクト一覧 →
                                    </Link>
                                </div>
                            </div>
                        )}
                    </div>
                )}

                {leftSlot}
            </div>

            <nav className="flex flex-wrap items-center gap-1" aria-label="メインナビゲーション">
                {rightSlot}
                <Link href="/projects" className={navLinkClass}>
                    ワークスペース
                </Link>
                <Link href="/settings/passkeys" className={navLinkClass}>
                    パスキー
                </Link>
                <Link href="/settings/tokens" className={navLinkClass} data-testid="nav-tokens">
                    PAT / MCP
                </Link>
                {auth.permissions.admin && showAdminLinks && (
                    <>
                        <Link href="/admin/projects" className={navLinkClass} data-testid="nav-admin-projects">
                            管理
                        </Link>
                        <Link href="/admin/invitations" className={navLinkClass}>
                            招待
                        </Link>
                    </>
                )}
                <button
                    type="button"
                    data-testid="theme-toggle"
                    onClick={toggleTheme}
                    className="rounded-md border border-[var(--ui-border)] bg-transparent px-2 py-1 text-xs font-medium text-[var(--ui-muted-fg)] transition-colors duration-150 hover:bg-[var(--ui-secondary)] hover:text-[var(--ui-fg)]"
                    title="ライト / ダーク切替"
                >
                    {theme === 'dark' ? 'ライト' : 'ダーク'}
                </button>
                <span className="hidden px-2 text-xs text-[var(--ui-muted-fg)] sm:inline" data-testid="current-user">
                    {auth.user?.email}
                </span>
                <button
                    type="button"
                    data-testid="logout"
                    className={navLinkClass}
                    onClick={() => router.post('/logout')}
                >
                    ログアウト
                </button>
            </nav>
        </header>
    );
}
