import { Fragment, type ReactNode } from 'react';

import MermaidDiagram from './MermaidDiagram';

export type ExtractedMermaid = {
    index: number;
    code: string;
    label: string;
};

type MarkdownBlock =
    | { type: 'heading'; level: number; text: string }
    | { type: 'mermaid'; code: string; index: number }
    | { type: 'er'; code: string }
    | { type: 'code'; lang: string; code: string }
    | { type: 'table'; headers: string[]; rows: string[][] }
    | { type: 'ul'; items: string[] }
    | { type: 'ol'; items: string[] }
    | { type: 'blockquote'; lines: string[] }
    | { type: 'hr' }
    | { type: 'paragraph'; text: string };

export function extractMermaidBlocks(body: string): ExtractedMermaid[] {
    const blocks = parseMarkdownBlocks(body);
    const out: ExtractedMermaid[] = [];
    for (const block of blocks) {
        if (block.type === 'mermaid') {
            const firstLine = block.code.trim().split('\n')[0] ?? 'Mermaid';
            out.push({ index: block.index, code: block.code, label: firstLine });
        }
    }
    return out;
}

function parseMarkdownBlocks(source: string): MarkdownBlock[] {
    const lines = source.replace(/\r\n/g, '\n').split('\n');
    const blocks: MarkdownBlock[] = [];
    let i = 0;
    let mermaidIndex = 0;

    while (i < lines.length) {
        const line = lines[i];
        const trimmed = line.trim();

        if (trimmed === '') {
            i++;
            continue;
        }

        // Fenced code blocks
        const fenceMatch = line.match(/^\s{0,3}(`{3,}|~{3,})\s*([a-zA-Z0-9_-]*)\s*$/);
        if (fenceMatch) {
            const fenceChar = fenceMatch[1][0];
            const fenceLen = fenceMatch[1].length;
            const lang = (fenceMatch[2] ?? '').toLowerCase();
            const closeRe = new RegExp(`^\\s{0,3}${fenceChar}{${fenceLen},}\\s*$`);
            const codeLines: string[] = [];
            i++;
            while (i < lines.length && !closeRe.test(lines[i])) {
                codeLines.push(lines[i]);
                i++;
            }
            if (i < lines.length) {
                i++;
            }
            const code = codeLines.join('\n');
            if (lang === 'mermaid') {
                blocks.push({ type: 'mermaid', code, index: mermaidIndex++ });
            } else if (lang === 'er') {
                blocks.push({ type: 'er', code });
            } else {
                blocks.push({ type: 'code', lang, code });
            }
            continue;
        }

        // Headings
        const headingMatch = line.match(/^(#{1,4})\s+(.+?)\s*#*$/);
        if (headingMatch) {
            blocks.push({ type: 'heading', level: headingMatch[1].length, text: headingMatch[2] });
            i++;
            continue;
        }

        // Horizontal rule
        if (/^(\*{3,}|-{3,}|_{3,})$/.test(trimmed)) {
            blocks.push({ type: 'hr' });
            i++;
            continue;
        }

        // Table
        if (
            line.includes('|') &&
            i + 1 < lines.length &&
            /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)+\|?\s*$/.test(lines[i + 1])
        ) {
            const splitRow = (row: string) =>
                row
                    .trim()
                    .replace(/^\|/, '')
                    .replace(/\|$/, '')
                    .split('|')
                    .map((cell) => cell.trim());
            const headers = splitRow(line);
            const rows: string[][] = [];
            i += 2;
            while (i < lines.length && lines[i].includes('|') && lines[i].trim() !== '') {
                rows.push(splitRow(lines[i]));
                i++;
            }
            blocks.push({ type: 'table', headers, rows });
            continue;
        }

        // Blockquote
        if (trimmed.startsWith('>')) {
            const quoteLines: string[] = [];
            while (i < lines.length && lines[i].trim().startsWith('>')) {
                quoteLines.push(lines[i].trim().replace(/^>\s?/, ''));
                i++;
            }
            blocks.push({ type: 'blockquote', lines: quoteLines });
            continue;
        }

        // Unordered list
        if (/^\s*[-*+]\s+/.test(line)) {
            const items: string[] = [];
            while (i < lines.length && /^\s*[-*+]\s+/.test(lines[i])) {
                items.push(lines[i].replace(/^\s*[-*+]\s+/, ''));
                i++;
            }
            blocks.push({ type: 'ul', items });
            continue;
        }

        // Ordered list
        if (/^\s*\d+\.\s+/.test(line)) {
            const items: string[] = [];
            while (i < lines.length && /^\s*\d+\.\s+/.test(lines[i])) {
                items.push(lines[i].replace(/^\s*\d+\.\s+/, ''));
                i++;
            }
            blocks.push({ type: 'ol', items });
            continue;
        }

        // Paragraph
        const paraLines: string[] = [];
        while (
            i < lines.length &&
            lines[i].trim() !== '' &&
            !/^\s{0,3}(`{3,}|~{3,})/.test(lines[i]) &&
            !/^#{1,4}\s+/.test(lines[i]) &&
            !/^\s*[-*+]\s+/.test(lines[i]) &&
            !/^\s*\d+\.\s+/.test(lines[i]) &&
            !lines[i].trim().startsWith('>')
        ) {
            paraLines.push(lines[i]);
            i++;
        }
        blocks.push({ type: 'paragraph', text: paraLines.join(' ') });
    }

    return blocks;
}

function isSafeHref(href: string): boolean {
    const trimmed = href.trim();
    if (trimmed.startsWith('https://') || trimmed.startsWith('http://')) {
        return true;
    }
    return trimmed.startsWith('/') && !trimmed.startsWith('//') && !trimmed.startsWith('/\\');
}

function renderInline(text: string, onSelectDoc?: (slug: string) => void): ReactNode[] {
    const pattern = /(`[^`]+`|\[\[[^\]]+\]\]|\*\*[^*]+\*\*|\[[^\]]+\]\([^)]+\))/g;
    const parts: ReactNode[] = [];
    let lastIndex = 0;
    let key = 0;

    for (const match of text.matchAll(pattern)) {
        const idx = match.index ?? 0;
        if (idx > lastIndex) {
            parts.push(<Fragment key={key++}>{text.slice(lastIndex, idx)}</Fragment>);
        }
        const token = match[0];
        if (token.startsWith('`') && token.endsWith('`')) {
            parts.push(
                <code
                    key={key++}
                    className="rounded bg-[var(--ui-muted)] px-1.5 py-0.5 font-mono text-[12.5px] text-[var(--ui-fg)]"
                >
                    {token.slice(1, -1)}
                </code>,
            );
        } else if (token.startsWith('[[') && token.endsWith(']]')) {
            const inner = token.slice(2, -2).trim();
            const [slugPart, labelPart] = inner.split('|');
            const slug = slugPart.trim();
            const label = (labelPart ?? slugPart).trim();
            parts.push(
                <button
                    key={key++}
                    type="button"
                    onClick={() => onSelectDoc?.(slug)}
                    className="inline rounded bg-[var(--ui-secondary)] px-1.5 py-0.5 font-medium text-[var(--project-accent)] underline decoration-[var(--project-accent)]/50 hover:opacity-85"
                >
                    {label}
                </button>,
            );
        } else if (token.startsWith('**') && token.endsWith('**')) {
            parts.push(
                <strong key={key++} className="font-semibold text-[var(--ui-fg)]">
                    {token.slice(2, -2)}
                </strong>,
            );
        } else if (token.startsWith('[')) {
            const linkMatch = token.match(/^\[([^\]]+)\]\(([^)]+)\)$/);
            if (linkMatch && isSafeHref(linkMatch[2])) {
                const external = linkMatch[2].startsWith('http');
                parts.push(
                    <a
                        key={key++}
                        href={linkMatch[2]}
                        target={external ? '_blank' : undefined}
                        rel={external ? 'noreferrer noopener' : undefined}
                        className="text-[var(--project-accent)] underline"
                    >
                        {linkMatch[1]}
                    </a>,
                );
            } else {
                parts.push(<Fragment key={key++}>{token}</Fragment>);
            }
        }
        lastIndex = idx + token.length;
    }

    if (lastIndex < text.length) {
        parts.push(<Fragment key={key++}>{text.slice(lastIndex)}</Fragment>);
    }

    return parts;
}

function parseErSummary(code: string): Array<{ name: string; kind: string; fields: number }> {
    try {
        const parsed = JSON.parse(code) as unknown;
        const list = Array.isArray(parsed) ? parsed : [parsed];
        return list
            .filter((item): item is Record<string, unknown> => Boolean(item && typeof item === 'object'))
            .map((item) => ({
                name: typeof item.name === 'string' ? item.name : 'Entity',
                kind: typeof item.kind === 'string' ? item.kind : 'table',
                fields: Array.isArray(item.fields) ? item.fields.length : 0,
            }));
    } catch {
        return [];
    }
}

interface MarkdownStageProps {
    body: string;
    selectedNode?: string | null;
    highlightedTargets?: string[];
    onSelectNode?: (nodeLabel: string) => void;
    onSelectDoc?: (slug: string) => void;
    onOpenErLayer?: (layer: 'data' | 'system') => void;
}

export default function MarkdownStage({
    body,
    selectedNode,
    highlightedTargets = [],
    onSelectNode,
    onSelectDoc,
    onOpenErLayer,
}: MarkdownStageProps) {
    const blocks = parseMarkdownBlocks(body);

    return (
        <div className="flex flex-col gap-4 text-[14px] leading-relaxed text-[var(--ui-fg)]">
            {blocks.map((block, idx) => {
                switch (block.type) {
                    case 'mermaid':
                        return (
                            <MermaidDiagram
                                key={idx}
                                code={block.code}
                                selectedNode={selectedNode}
                                highlightedTargets={highlightedTargets}
                                onSelectNode={onSelectNode}
                            />
                        );
                    case 'er': {
                        const entities = parseErSummary(block.code);
                        const hasData = entities.some((e) => e.kind === 'table' || e.kind === 'view');
                        const hasSystem = entities.some((e) => e.kind === 'service' || e.kind === 'stream');
                        return (
                            <div
                                key={idx}
                                className="rounded-lg border border-[var(--ui-border)] bg-[var(--ui-bg)] p-3"
                            >
                                <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                                    <span className="text-xs font-semibold text-[var(--ui-fg)]">
                                        ER 定義ブロック ({entities.length} エンティティ)
                                    </span>
                                    <div className="flex gap-1.5">
                                        {hasData && onOpenErLayer && (
                                            <button
                                                type="button"
                                                onClick={() => onOpenErLayer('data')}
                                                className="rounded border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-0.5 text-xs font-medium text-[var(--project-accent)] hover:bg-[var(--ui-secondary)]"
                                            >
                                                DB ER で開く →
                                            </button>
                                        )}
                                        {hasSystem && onOpenErLayer && (
                                            <button
                                                type="button"
                                                onClick={() => onOpenErLayer('system')}
                                                className="rounded border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-0.5 text-xs font-medium text-[var(--project-accent)] hover:bg-[var(--ui-secondary)]"
                                            >
                                                システム構成で開く →
                                            </button>
                                        )}
                                    </div>
                                </div>
                                {entities.length > 0 ? (
                                    <div className="flex flex-wrap gap-2">
                                        {entities.map((ent) => (
                                            <button
                                                key={ent.name}
                                                type="button"
                                                onClick={() => onSelectNode?.(ent.name)}
                                                className="rounded-md border border-[var(--ui-border)] bg-[var(--ui-card)] px-2.5 py-1 text-left text-xs hover:border-[var(--project-accent)]"
                                            >
                                                <span className="font-semibold text-[var(--ui-fg)]">{ent.name}</span>
                                                <span className="ml-1.5 text-[var(--ui-muted-fg)]">
                                                    {ent.kind} · {ent.fields} fields
                                                </span>
                                            </button>
                                        ))}
                                    </div>
                                ) : (
                                    <pre className="overflow-x-auto font-mono text-xs text-[var(--ui-muted-fg)]">
                                        {block.code}
                                    </pre>
                                )}
                            </div>
                        );
                    }
                    case 'code':
                        return (
                            <div
                                key={idx}
                                className="overflow-hidden rounded-lg border border-[var(--ui-border)] bg-[var(--ui-bg)]"
                            >
                                {block.lang && (
                                    <div className="border-b border-[var(--ui-border)] bg-[var(--ui-muted)] px-3 py-1 font-mono text-[11px] text-[var(--ui-muted-fg)]">
                                        {block.lang}
                                    </div>
                                )}
                                <pre className="overflow-x-auto p-3 font-mono text-[12.5px] leading-relaxed text-[var(--ui-fg)]">
                                    <code>{block.code}</code>
                                </pre>
                            </div>
                        );
                    case 'heading': {
                        const cls =
                            block.level === 1
                                ? 'text-lg font-bold tracking-tight mt-2'
                                : block.level === 2
                                  ? 'text-base font-bold tracking-tight mt-2 border-b border-[var(--ui-border)] pb-1'
                                  : 'text-sm font-semibold mt-1';
                        return (
                            <div key={idx} className="group flex items-center gap-2">
                                <div className={cls}>{renderInline(block.text, onSelectDoc)}</div>
                                {onSelectNode && (
                                    <button
                                        type="button"
                                        onClick={() => onSelectNode(block.text)}
                                        className="rounded px-1.5 py-0.5 text-[11px] text-[var(--ui-muted-fg)] opacity-0 transition-opacity duration-150 group-hover:opacity-100 hover:bg-[var(--ui-secondary)] hover:text-[var(--project-accent)]"
                                        title="この見出しをコメント対象に選択"
                                    >
                                        #コメント対象
                                    </button>
                                )}
                            </div>
                        );
                    }
                    case 'table':
                        return (
                            <div
                                key={idx}
                                className="max-h-72 overflow-auto rounded-lg border border-[var(--ui-border)]"
                            >
                                <table className="atlas-sticky-table w-full border-collapse text-left text-[13px]">
                                    <thead>
                                        <tr>
                                            {block.headers.map((h, hIdx) => (
                                                <th key={hIdx} className="px-3 py-2 font-semibold whitespace-nowrap">
                                                    {renderInline(h, onSelectDoc)}
                                                </th>
                                            ))}
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {block.rows.map((row, rIdx) => (
                                            <tr key={rIdx} className="border-t border-[var(--ui-border)]">
                                                {row.map((cell, cIdx) => (
                                                    <td key={cIdx} className="px-3 py-2 align-top">
                                                        {renderInline(cell, onSelectDoc)}
                                                    </td>
                                                ))}
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
                            </div>
                        );
                    case 'ul':
                        return (
                            <ul key={idx} className="list-disc space-y-1 pl-5">
                                {block.items.map((item, iIdx) => (
                                    <li key={iIdx}>{renderInline(item, onSelectDoc)}</li>
                                ))}
                            </ul>
                        );
                    case 'ol':
                        return (
                            <ol key={idx} className="list-decimal space-y-1 pl-5">
                                {block.items.map((item, iIdx) => (
                                    <li key={iIdx}>{renderInline(item, onSelectDoc)}</li>
                                ))}
                            </ol>
                        );
                    case 'blockquote':
                        return (
                            <blockquote
                                key={idx}
                                className="border-l-2 border-[var(--project-accent)] bg-[var(--ui-muted)]/60 px-3 py-2 text-[var(--ui-muted-fg)]"
                            >
                                {block.lines.map((l, lIdx) => (
                                    <p key={lIdx} className="m-0">
                                        {renderInline(l, onSelectDoc)}
                                    </p>
                                ))}
                            </blockquote>
                        );
                    case 'hr':
                        return <hr key={idx} className="border-[var(--ui-border)]" />;
                    case 'paragraph':
                        return (
                            <p key={idx} className="m-0 max-w-[72ch]">
                                {renderInline(block.text, onSelectDoc)}
                            </p>
                        );
                }
            })}
        </div>
    );
}
