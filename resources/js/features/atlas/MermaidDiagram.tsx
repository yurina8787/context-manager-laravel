import mermaid from 'mermaid';
import { useEffect, useId, useRef, useState } from 'react';

interface MermaidDiagramProps {
    code: string;
    title?: string;
    selectedNode?: string | null;
    highlightedTargets?: string[];
    onSelectNode?: (nodeLabel: string) => void;
    compact?: boolean;
}

let mermaidInitialized = false;

function ensureMermaidInit() {
    if (mermaidInitialized) {
        return;
    }
    mermaid.initialize({
        startOnLoad: false,
        securityLevel: 'strict',
        secure: ['secure', 'securityLevel', 'startOnLoad', 'maxTextSize', 'themeCSS', 'fontFamily', 'htmlLabels'],
        theme: 'neutral',
        // HTML labels live in <foreignObject>, which mountSvgSafely strips, so every diagram uses SVG text.
        htmlLabels: false,
        flowchart: { htmlLabels: false },
    });
    mermaidInitialized = true;
}

function isSafeSvgHref(value: string): boolean {
    return /^#[A-Za-z0-9._:-]+$/.test(value.trim());
}

function sanitizeSvgTree(root: Element): void {
    for (const el of Array.from(
        root.querySelectorAll('script, foreignObject, animate, set, animateMotion, animateTransform'),
    )) {
        el.remove();
    }
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT);
    let node: Node | null = walker.currentNode;
    while (node) {
        if (node instanceof Element) {
            for (const attr of Array.from(node.attributes)) {
                const lower = attr.name.toLowerCase();
                if (
                    lower.startsWith('on') ||
                    ((lower === 'href' || lower === 'xlink:href') && !isSafeSvgHref(attr.value))
                ) {
                    node.removeAttribute(attr.name);
                }
            }
        }
        node = walker.nextNode();
    }
}

function matchesTargetLabel(label: string, target: string): boolean {
    const lowerLabel = label.toLowerCase();
    if (lowerLabel === target) {
        return true;
    }
    const tokens = lowerLabel.split(/[\s:()[\]{},./_-]+/).filter(Boolean);
    return tokens.includes(target);
}

function mountSvgSafely(
    container: HTMLElement,
    svgText: string,
    onSelectNode?: (label: string) => void,
    highlightedTargets: string[] = [],
): void {
    const parser = new DOMParser();
    const doc = parser.parseFromString(svgText, 'image/svg+xml');
    const svg = doc.documentElement;
    if (!svg || svg.tagName.toLowerCase() !== 'svg' || doc.querySelector('parsererror')) {
        throw new Error('SVG の解析に失敗しました。');
    }
    sanitizeSvgTree(svg);
    const imported = document.importNode(svg, true);
    imported.style.maxWidth = '100%';
    imported.style.height = 'auto';

    const normalizedTargets = highlightedTargets.map((t) => t.trim().toLowerCase()).filter(Boolean);
    const interactive = imported.querySelectorAll('g.node, g.statediagram-state, g.cluster, g.actor');
    for (const group of Array.from(interactive)) {
        const label = group.textContent?.replace(/\s+/g, ' ').trim() ?? '';
        if (label && normalizedTargets.some((target) => matchesTargetLabel(label, target))) {
            group.setAttribute('data-ai-highlighted', 'true');
            (group as SVGElement).style.filter = 'drop-shadow(0 0 6px var(--project-accent))';
        }
        if (onSelectNode) {
            (group as SVGElement).style.cursor = 'pointer';
            group.addEventListener('click', (ev) => {
                ev.stopPropagation();
                if (label) {
                    onSelectNode(label);
                }
            });
        }
    }

    container.replaceChildren(imported);
}

export default function MermaidDiagram({
    code,
    title,
    selectedNode,
    highlightedTargets = [],
    onSelectNode,
    compact = false,
}: MermaidDiagramProps) {
    const rawId = useId().replace(/[^a-zA-Z0-9]/g, '');
    const containerRef = useRef<HTMLDivElement>(null);
    const modalContainerRef = useRef<HTMLDivElement>(null);
    const [svgMarkup, setSvgMarkup] = useState<string | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [zoom, setZoom] = useState(1);
    const [pan, setPan] = useState({ x: 0, y: 0 });
    const [fullscreen, setFullscreen] = useState(false);
    const dragRef = useRef<{ x: number; y: number; px: number; py: number } | null>(null);
    const onSelectNodeRef = useRef(onSelectNode);
    onSelectNodeRef.current = onSelectNode;

    useEffect(() => {
        let cancelled = false;
        ensureMermaidInit();

        async function render() {
            try {
                const { svg } = await mermaid.render(`mmd_${rawId}_${Date.now()}`, code.trim());
                if (!cancelled) {
                    setError(null);
                    setSvgMarkup(svg);
                }
            } catch (err) {
                if (!cancelled) {
                    setSvgMarkup(null);
                    setError(err instanceof Error ? err.message : 'Mermaid 図の描画に失敗しました。');
                }
            }
        }

        void render();
        return () => {
            cancelled = true;
        };
    }, [code, rawId]);

    const targetsKey = highlightedTargets.join('\u0000');

    useEffect(() => {
        if (!svgMarkup || !containerRef.current) {
            return;
        }
        try {
            mountSvgSafely(
                containerRef.current,
                svgMarkup,
                (label) => onSelectNodeRef.current?.(label),
                highlightedTargets,
            );
        } catch (err) {
            setError(err instanceof Error ? err.message : 'SVG 表示に失敗しました。');
        }
    }, [svgMarkup, targetsKey]);

    useEffect(() => {
        if (!fullscreen || !svgMarkup || !modalContainerRef.current) {
            return;
        }
        try {
            mountSvgSafely(
                modalContainerRef.current,
                svgMarkup,
                (label) => onSelectNodeRef.current?.(label),
                highlightedTargets,
            );
        } catch {
            // Error already surfaced on main view.
        }
    }, [fullscreen, svgMarkup, targetsKey]);

    const firstLine = code.trim().split('\n')[0] ?? 'Mermaid';
    const heading = title || `図表: ${firstLine}`;

    return (
        <div
            data-testid="mermaid-diagram-card"
            className="overflow-hidden rounded-lg border border-[var(--ui-border)] bg-[var(--ui-bg)]"
        >
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--ui-border)] bg-[var(--ui-muted)] px-3 py-1.5">
                <span className="truncate text-xs font-semibold text-[var(--ui-fg)]">{heading}</span>
                {!compact && (
                    <div className="flex items-center gap-1">
                        {selectedNode && (
                            <span className="mr-1 rounded bg-[var(--ui-secondary)] px-1.5 py-0.5 text-[11px] text-[var(--project-accent)]">
                                選択中: {selectedNode}
                            </span>
                        )}
                        <button
                            type="button"
                            onClick={() => setZoom((z) => Math.max(0.5, Number((z - 0.15).toFixed(2))))}
                            className="rounded border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-0.5 text-xs text-[var(--ui-fg)] hover:bg-[var(--ui-secondary)]"
                            aria-label="縮小"
                        >
                            −
                        </button>
                        <button
                            type="button"
                            onClick={() => {
                                setZoom(1);
                                setPan({ x: 0, y: 0 });
                            }}
                            className="rounded border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-0.5 text-xs tabular-nums text-[var(--ui-fg)] hover:bg-[var(--ui-secondary)]"
                        >
                            {Math.round(zoom * 100)}%
                        </button>
                        <button
                            type="button"
                            onClick={() => setZoom((z) => Math.min(2.5, Number((z + 0.15).toFixed(2))))}
                            className="rounded border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-0.5 text-xs text-[var(--ui-fg)] hover:bg-[var(--ui-secondary)]"
                            aria-label="拡大"
                        >
                            +
                        </button>
                        <button
                            type="button"
                            onClick={() => setFullscreen(true)}
                            className="rounded border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-0.5 text-xs text-[var(--ui-fg)] hover:bg-[var(--ui-secondary)]"
                        >
                            全画面
                        </button>
                    </div>
                )}
            </div>

            {error ? (
                <div className="p-3 text-xs">
                    <p className="mb-2 font-medium text-[var(--ui-destructive)]">{error}</p>
                    <pre className="overflow-x-auto rounded bg-[var(--ui-card)] p-2 font-mono text-[12px] text-[var(--ui-muted-fg)]">
                        {code}
                    </pre>
                </div>
            ) : (
                <div
                    className={`overflow-auto bg-white p-3 ${compact ? 'max-h-56' : 'min-h-[220px] cursor-grab active:cursor-grabbing'}`}
                    onPointerDown={(e) => {
                        if (compact || e.button !== 0) {
                            return;
                        }
                        dragRef.current = { x: e.clientX, y: e.clientY, px: pan.x, py: pan.y };
                    }}
                    onPointerMove={(e) => {
                        if (!dragRef.current) {
                            return;
                        }
                        setPan({
                            x: dragRef.current.px + (e.clientX - dragRef.current.x),
                            y: dragRef.current.py + (e.clientY - dragRef.current.y),
                        });
                    }}
                    onPointerUp={() => {
                        dragRef.current = null;
                    }}
                    onPointerLeave={() => {
                        dragRef.current = null;
                    }}
                >
                    <div
                        ref={containerRef}
                        style={{
                            transform: `translate(${pan.x}px, ${pan.y}px) scale(${zoom})`,
                            transformOrigin: 'top left',
                        }}
                        className="inline-block min-w-full"
                    />
                </div>
            )}

            {fullscreen && (
                <div
                    role="dialog"
                    aria-modal="true"
                    aria-label={heading}
                    className="fixed inset-0 z-50 flex flex-col bg-black/75 p-4"
                    onClick={() => setFullscreen(false)}
                >
                    <div
                        className="flex flex-1 flex-col overflow-hidden rounded-xl border border-[var(--ui-border)] bg-[var(--ui-card)] shadow-2xl"
                        onClick={(e) => e.stopPropagation()}
                    >
                        <div className="flex items-center justify-between border-b border-[var(--ui-border)] bg-[var(--ui-muted)] px-4 py-2.5">
                            <span className="text-sm font-semibold text-[var(--ui-fg)]">{heading}</span>
                            <button
                                type="button"
                                onClick={() => setFullscreen(false)}
                                className="rounded-md border border-[var(--ui-border)] bg-[var(--ui-card)] px-3 py-1 text-xs font-medium text-[var(--ui-fg)] hover:bg-[var(--ui-secondary)]"
                            >
                                閉じる
                            </button>
                        </div>
                        <div className="flex-1 overflow-auto bg-white p-6">
                            <div ref={modalContainerRef} className="mx-auto max-w-6xl" />
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}
