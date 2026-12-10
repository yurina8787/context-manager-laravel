import { useState } from 'react';

import type { Disclosure } from '../types';
import { cardClass, secondaryButton } from './ui';

async function copy(text: string) {
    try {
        await navigator.clipboard.writeText(text);
    } catch {
        const area = document.createElement('textarea');
        area.value = text;
        document.body.appendChild(area);
        area.select();
        document.execCommand('copy');
        area.remove();
    }
}

interface Props {
    title: string;
    disclosure: Disclosure;
    onClose: () => void;
}

// Shows a one-time link once. Nothing here is kept after the page is left.
export default function CopyBlock({ title, disclosure, onClose }: Props) {
    const [copied, setCopied] = useState<string | null>(null);

    async function copyText(kind: string, text: string) {
        await copy(text);
        setCopied(kind);
    }

    return (
        <section
            data-testid="disclosure"
            className={`${cardClass} shrink-0 border-[var(--ui-warning)]/50 bg-[var(--ui-warning-surface)]`}
        >
            <h2 className="text-base font-semibold text-[var(--ui-fg)]">{title}</h2>
            <p className="mt-1 text-sm text-[var(--ui-warning)]">
                この画面を閉じると二度と表示されません。いまコピーして相手に渡してください。
            </p>
            <label className="mt-3 block text-xs font-medium text-[var(--ui-muted-fg)]">URL</label>
            <input
                data-testid="issued-url"
                readOnly
                value={disclosure.url}
                className="w-full rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] px-3 py-1.5 font-mono text-xs text-[var(--ui-fg)]"
            />
            {disclosure.code && (
                <p className="mt-2 text-sm text-[var(--ui-fg)]">
                    確認コード: <strong data-testid="issued-code">{disclosure.code}</strong>
                </p>
            )}
            <label className="mt-3 block text-xs font-medium text-[var(--ui-muted-fg)]">
                チャット貼り付け用の案内文
            </label>
            <textarea
                data-testid="issued-guidance"
                readOnly
                rows={4}
                value={disclosure.guidance}
                className="w-full rounded-md border border-[var(--ui-border)] bg-[var(--ui-bg)] px-3 py-1.5 text-xs text-[var(--ui-fg)]"
            />
            <div className="mt-3 flex flex-wrap gap-2">
                <button
                    type="button"
                    data-testid="copy-url"
                    className={secondaryButton}
                    onClick={() => copyText('url', disclosure.url)}
                >
                    URL をコピー
                </button>
                <button
                    type="button"
                    data-testid="copy-guidance"
                    className={secondaryButton}
                    onClick={() => copyText('guidance', disclosure.guidance)}
                >
                    案内文をコピー
                </button>
                <button type="button" data-testid="close-disclosure" className={secondaryButton} onClick={onClose}>
                    閉じる
                </button>
                {copied && (
                    <span data-testid="copied" className="self-center text-xs text-[var(--ui-success)]">
                        コピーしました
                    </span>
                )}
            </div>
        </section>
    );
}
