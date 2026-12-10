import { primaryButton, secondaryButton } from '../../components/ui';
import type { FocusHighlightEvent } from '../../types';

const VIEW_LABELS: Record<FocusHighlightEvent['view'], string> = {
    document: 'ビジュアル / 文書',
    diagram: '図表',
    data: 'DB ER',
    system: 'システム構成',
    tasks: 'タスク (Kanban)',
};

interface FollowAIBannerProps {
    highlight: FocusHighlightEvent;
    followAI: boolean;
    onJump: (event: FocusHighlightEvent) => void;
    onDismiss: () => void;
}

export default function FollowAIBanner({ highlight, followAI, onJump, onDismiss }: FollowAIBannerProps) {
    const viewLabel = VIEW_LABELS[highlight.view] ?? highlight.view;

    if (followAI) {
        return (
            <div
                role="status"
                data-testid="follow-ai-active-callout"
                className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-[var(--project-accent)]/40 bg-[color-mix(in_srgb,var(--project-accent)_10%,var(--ui-card))] px-4 py-1.5 text-xs text-[var(--ui-fg)]"
            >
                <div className="flex min-w-0 flex-wrap items-center gap-2">
                    <span className="inline-flex items-center gap-1 rounded-full bg-[var(--project-accent)] px-2 py-0.5 text-[11px] font-semibold text-white">
                        AI追従中
                    </span>
                    <span className="font-semibold text-[var(--ui-fg)]">{highlight.actorName}</span>
                    <span className="rounded bg-[var(--ui-secondary)] px-1.5 py-0.5 text-[11px] text-[var(--ui-muted-fg)]">
                        {viewLabel}
                        {highlight.docId ? ` · ${highlight.docId}` : ''}
                    </span>
                    {highlight.message && <span className="text-[var(--ui-fg)]">{highlight.message}</span>}
                    {highlight.targets?.map((target) => (
                        <span
                            key={target}
                            data-testid={`follow-ai-target-${target}`}
                            className="rounded border border-[var(--project-accent)]/50 bg-[var(--ui-card)] px-1.5 py-0.5 font-mono text-[11px] font-semibold text-[var(--project-accent)]"
                        >
                            {target}
                        </span>
                    ))}
                </div>
                <button type="button" onClick={onDismiss} className={secondaryButton}>
                    クリア
                </button>
            </div>
        );
    }

    return (
        <div
            role="status"
            data-testid="follow-ai-banner"
            className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-[var(--project-accent)]/45 bg-[color-mix(in_srgb,var(--project-accent)_8%,var(--ui-card))] px-4 py-2 text-xs text-[var(--ui-fg)]"
        >
            <div className="flex min-w-0 flex-wrap items-center gap-2">
                <span className="inline-flex items-center gap-1 rounded-full border border-[var(--project-accent)]/50 bg-[var(--ui-card)] px-2 py-0.5 text-[11px] font-semibold text-[var(--project-accent)]">
                    AI がここを指しています
                </span>
                <span className="font-medium text-[var(--ui-fg)]">{highlight.actorName}</span>
                <span className="rounded bg-[var(--ui-secondary)] px-1.5 py-0.5 text-[11px] text-[var(--ui-muted-fg)]">
                    {viewLabel}
                    {highlight.docId ? ` · ${highlight.docId}` : ''}
                </span>
                {highlight.message && <span className="text-[var(--ui-fg)]">{highlight.message}</span>}
                {highlight.targets?.map((target) => (
                    <span
                        key={target}
                        className="rounded border border-[var(--project-accent)]/40 bg-[var(--ui-card)] px-1.5 py-0.5 font-mono text-[11px] text-[var(--project-accent)]"
                    >
                        {target}
                    </span>
                ))}
            </div>
            <div className="flex items-center gap-1.5">
                <button
                    type="button"
                    data-testid="follow-ai-jump"
                    onClick={() => onJump(highlight)}
                    className={primaryButton}
                >
                    移動する
                </button>
                <button type="button" onClick={onDismiss} className={secondaryButton}>
                    閉じる
                </button>
            </div>
        </div>
    );
}
