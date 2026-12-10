import { useState } from 'react';

interface HtmlSandboxFrameProps {
    src: string;
    title: string;
    isSimulation?: boolean;
    dragging?: boolean;
}

export default function HtmlSandboxFrame({
    src,
    title,
    isSimulation = false,
    dragging = false,
}: HtmlSandboxFrameProps) {
    const [reloadKey, setReloadKey] = useState(0);
    const [fullscreen, setFullscreen] = useState(false);

    const frameContent = (
        <div
            className={`flex flex-col overflow-hidden rounded-lg border border-[var(--ui-border)] bg-[var(--ui-card)] ${
                fullscreen ? 'fixed inset-4 z-50 shadow-2xl' : 'min-h-[540px] flex-1'
            }`}
        >
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--ui-border)] bg-[var(--ui-muted)] px-3 py-2 text-xs text-[var(--ui-muted-fg)]">
                <div className="flex items-center gap-2">
                    <span className="inline-block h-2 w-2 rounded-full bg-[var(--ui-success)]" aria-hidden="true" />
                    <strong className="text-[var(--ui-fg)]">隔離 HTML サンドボックス</strong>
                    <span>
                        ({isSimulation ? '一時シミュレーション / ' : ''}opaque origin / Cookie・親DOM・通信遮断)
                    </span>
                </div>
                <div className="flex items-center gap-1.5">
                    <button
                        type="button"
                        onClick={() => setReloadKey((k) => k + 1)}
                        className="rounded border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-0.5 text-xs text-[var(--ui-fg)] hover:bg-[var(--ui-secondary)]"
                    >
                        再読込
                    </button>
                    <button
                        type="button"
                        onClick={() => setFullscreen((f) => !f)}
                        className="rounded border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-0.5 text-xs text-[var(--ui-fg)] hover:bg-[var(--ui-secondary)]"
                    >
                        {fullscreen ? '閉じる' : '全画面'}
                    </button>
                </div>
            </div>
            <div className="relative flex-1 bg-white">
                {dragging && <div className="absolute inset-0 z-10" />}
                <iframe
                    key={`${src}:${reloadKey}`}
                    data-testid="html-sandbox-iframe"
                    sandbox="allow-scripts"
                    referrerPolicy="no-referrer"
                    src={src}
                    title={title}
                    className="h-full min-h-[500px] w-full border-0"
                />
            </div>
        </div>
    );

    if (fullscreen) {
        return (
            <>
                <div
                    className="fixed inset-0 z-40 bg-black/70"
                    onClick={() => setFullscreen(false)}
                    aria-hidden="true"
                />
                {frameContent}
            </>
        );
    }

    return frameContent;
}
