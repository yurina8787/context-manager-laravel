import { useMemo, useRef, useState } from 'react';

import type { AtlasEdge, AtlasLayerGraph, PositionedEntity } from '../../types';

interface ErCanvasProps {
    layer: 'data' | 'system';
    graph: AtlasLayerGraph;
    allEdges: AtlasEdge[];
    highlightedTargets?: string[];
    onSelectDoc: (slug: string) => void;
    onSelectAnchor: (anchor: string, docId?: string) => void;
    onSwitchLayer: (layer: 'data' | 'system') => void;
}

const HEADER_HEIGHT = 44;
const ROW_HEIGHT = 24;

export default function ErCanvas({
    layer,
    graph,
    allEdges,
    highlightedTargets = [],
    onSelectDoc,
    onSelectAnchor,
    onSwitchLayer,
}: ErCanvasProps) {
    const [zoom, setZoom] = useState(1);
    const [pan, setPan] = useState({ x: 0, y: 0 });
    const [selectedEntity, setSelectedEntity] = useState<string | null>(null);
    const [selectedField, setSelectedField] = useState<string | null>(null);
    const dragRef = useRef<{ x: number; y: number; px: number; py: number } | null>(null);

    const entityMap = useMemo(() => {
        const m = new Map<string, PositionedEntity>();
        for (const e of graph.entities) {
            m.set(e.name, e);
        }
        return m;
    }, [graph.entities]);

    const connectedNames = useMemo(() => {
        if (!selectedEntity) {
            return null;
        }
        const set = new Set<string>([selectedEntity]);
        for (const edge of graph.edges) {
            if (edge.from === selectedEntity) {
                set.add(edge.to);
            }
            if (edge.to === selectedEntity) {
                set.add(edge.from);
            }
        }
        return set;
    }, [graph.edges, selectedEntity]);

    const crossLayerEdges = useMemo(
        () => allEdges.filter((e) => e.crossLayer && (e.fromLayer === layer || e.toLayer === layer)),
        [allEdges, layer],
    );

    const activeEntityObj = selectedEntity ? (entityMap.get(selectedEntity) ?? null) : null;
    const width = Math.max(680, graph.canvas?.width ?? 680);
    const height = Math.max(400, graph.canvas?.height ?? 400);

    return (
        <div data-testid={`er-canvas-${layer}`} className="flex min-h-0 flex-1 flex-col gap-3">
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--ui-border)] bg-[var(--ui-muted)] px-3 py-2">
                <div className="flex items-center gap-2 text-xs">
                    <strong className="text-[var(--ui-fg)]">
                        {layer === 'data'
                            ? 'DB ER (layers.data: table / view)'
                            : 'システム構成 (layers.system: service / stream)'}
                    </strong>
                    <span className="text-[var(--ui-muted-fg)] tabular-nums">
                        {graph.entities.length} エンティティ / {graph.edges.length} 関連
                    </span>
                </div>
                <div className="flex items-center gap-1.5">
                    {selectedEntity && (
                        <button
                            type="button"
                            onClick={() => {
                                setSelectedEntity(null);
                                setSelectedField(null);
                            }}
                            className="rounded border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-0.5 text-xs text-[var(--ui-muted-fg)] hover:text-[var(--ui-fg)]"
                        >
                            選択解除
                        </button>
                    )}
                    <button
                        type="button"
                        onClick={() => setZoom((z) => Math.max(0.5, Number((z - 0.15).toFixed(2))))}
                        className="rounded border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-0.5 text-xs text-[var(--ui-fg)]"
                    >
                        −
                    </button>
                    <button
                        type="button"
                        onClick={() => {
                            setZoom(1);
                            setPan({ x: 0, y: 0 });
                        }}
                        className="rounded border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-0.5 text-xs tabular-nums text-[var(--ui-fg)]"
                    >
                        {Math.round(zoom * 100)}%
                    </button>
                    <button
                        type="button"
                        onClick={() => setZoom((z) => Math.min(2, Number((z + 0.15).toFixed(2))))}
                        className="rounded border border-[var(--ui-border)] bg-[var(--ui-card)] px-2 py-0.5 text-xs text-[var(--ui-fg)]"
                    >
                        +
                    </button>
                </div>
            </div>

            {graph.entities.length === 0 ? (
                <div className="rounded-lg border border-dashed border-[var(--ui-border)] bg-[var(--ui-bg)] p-8 text-center text-sm text-[var(--ui-muted-fg)]">
                    このレイヤー（{layer === 'data' ? 'table / view' : 'service / stream'}）に該当する{' '}
                    <code className="font-mono">```er</code> 定義はまだありません。
                </div>
            ) : (
                <div
                    className="relative min-h-[380px] flex-1 cursor-grab overflow-auto rounded-lg border border-[var(--ui-border)] bg-[var(--ui-bg)] active:cursor-grabbing"
                    onPointerDown={(e) => {
                        if (e.button !== 0 || (e.target as HTMLElement).closest('[data-er-interactive="true"]')) {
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
                    <svg
                        width={width * zoom}
                        height={height * zoom}
                        viewBox={`0 0 ${width} ${height}`}
                        style={{ transform: `translate(${pan.x}px, ${pan.y}px)` }}
                        className="block"
                    >
                        <defs>
                            <marker
                                id={`er-arrow-${layer}`}
                                viewBox="0 0 10 10"
                                refX="8"
                                refY="5"
                                markerWidth="6"
                                markerHeight="6"
                                orient="auto-start-reverse"
                            >
                                <path d="M 0 1 L 10 5 L 0 9 z" fill="var(--ui-muted-fg)" />
                            </marker>
                            <marker
                                id={`er-arrow-active-${layer}`}
                                viewBox="0 0 10 10"
                                refX="8"
                                refY="5"
                                markerWidth="6"
                                markerHeight="6"
                                orient="auto-start-reverse"
                            >
                                <path d="M 0 1 L 10 5 L 0 9 z" fill="var(--project-accent)" />
                            </marker>
                        </defs>

                        {/* Intra-layer edges */}
                        {graph.edges.map((edge) => {
                            const from = entityMap.get(edge.from);
                            const to = entityMap.get(edge.to);
                            if (!from || !to) {
                                return null;
                            }
                            const fromRight = from.x + from.width <= to.x;
                            const x1 = fromRight ? from.x + from.width : from.x + from.width / 2;
                            const y1 = from.y + from.height / 2;
                            const x2 = fromRight ? to.x : to.x + to.width / 2;
                            const y2 = to.y + to.height / 2;
                            const cx = (x1 + x2) / 2;
                            const pathD = `M ${x1} ${y1} C ${cx} ${y1}, ${cx} ${y2}, ${x2} ${y2}`;
                            const active = selectedEntity === edge.from || selectedEntity === edge.to;
                            const dimmed = Boolean(selectedEntity && !active);
                            const labelText = [edge.label, edge.cardinality].filter(Boolean).join(' ');

                            return (
                                <g key={edge.id} opacity={dimmed ? 0.2 : 1}>
                                    <path
                                        d={pathD}
                                        fill="none"
                                        stroke={active ? 'var(--project-accent)' : 'var(--ui-muted-fg)'}
                                        strokeWidth={active ? 2 : 1.4}
                                        markerEnd={`url(#${active ? `er-arrow-active-${layer}` : `er-arrow-${layer}`})`}
                                    />
                                    {labelText && (
                                        <text
                                            x={cx}
                                            y={(y1 + y2) / 2 - 5}
                                            textAnchor="middle"
                                            fill="var(--ui-muted-fg)"
                                            fontSize="11"
                                        >
                                            {labelText}
                                        </text>
                                    )}
                                </g>
                            );
                        })}

                        {/* Entity cards */}
                        {graph.entities.map((entity) => {
                            const isSelected = selectedEntity === entity.name;
                            const isAiHighlighted = highlightedTargets.some(
                                (t) =>
                                    t.toLowerCase() === entity.name.toLowerCase() ||
                                    t.toLowerCase().startsWith(`${entity.name.toLowerCase()}.`),
                            );
                            const dimmed = Boolean(
                                connectedNames && !connectedNames.has(entity.name) && !isAiHighlighted,
                            );
                            const cardHeight = Math.max(
                                entity.height,
                                HEADER_HEIGHT + Math.max(1, entity.fields.length) * ROW_HEIGHT + 8,
                            );

                            return (
                                <g
                                    key={entity.name}
                                    data-testid={`er-entity-${entity.name}`}
                                    data-ai-highlighted={isAiHighlighted ? 'true' : 'false'}
                                    data-er-interactive="true"
                                    opacity={dimmed ? 0.35 : 1}
                                    className="cursor-pointer"
                                    onClick={() => {
                                        setSelectedEntity(entity.name);
                                        setSelectedField(null);
                                        onSelectAnchor(entity.name, entity.docId);
                                    }}
                                >
                                    {isAiHighlighted && (
                                        <rect
                                            x={entity.x - 4}
                                            y={entity.y - 4}
                                            width={entity.width + 8}
                                            height={cardHeight + 8}
                                            rx={11}
                                            fill="none"
                                            stroke="var(--project-accent)"
                                            strokeWidth={3}
                                            strokeDasharray="6 3"
                                        />
                                    )}
                                    <rect
                                        x={entity.x}
                                        y={entity.y}
                                        width={entity.width}
                                        height={cardHeight}
                                        rx={8}
                                        fill="var(--ui-card)"
                                        stroke={
                                            isSelected || isAiHighlighted ? 'var(--project-accent)' : 'var(--ui-border)'
                                        }
                                        strokeWidth={isSelected || isAiHighlighted ? 2.4 : 1.2}
                                    />
                                    <rect
                                        x={entity.x + 1}
                                        y={entity.y + 1}
                                        width={entity.width - 2}
                                        height={HEADER_HEIGHT - 1}
                                        rx={7}
                                        fill="var(--ui-muted)"
                                    />
                                    <text
                                        x={entity.x + 12}
                                        y={entity.y + 20}
                                        fill="var(--ui-fg)"
                                        fontSize="13"
                                        fontWeight="700"
                                    >
                                        {entity.name}
                                    </text>
                                    <text
                                        x={entity.x + entity.width - 10}
                                        y={entity.y + 20}
                                        textAnchor="end"
                                        fill="var(--project-accent)"
                                        fontSize="10.5"
                                        fontWeight="600"
                                    >
                                        {entity.kind}
                                    </text>
                                    <text x={entity.x + 12} y={entity.y + 36} fill="var(--ui-muted-fg)" fontSize="10.5">
                                        {entity.logicalName || entity.docId}
                                    </text>

                                    {entity.fields.map((field, fIdx) => {
                                        const fy = entity.y + HEADER_HEIGHT + 4 + fIdx * ROW_HEIGHT;
                                        const fieldAnchor = `${entity.name}.${field.name}`;
                                        const isFieldSelected = selectedField === fieldAnchor;
                                        return (
                                            <g
                                                key={field.name}
                                                onClick={(ev) => {
                                                    ev.stopPropagation();
                                                    setSelectedEntity(entity.name);
                                                    setSelectedField(fieldAnchor);
                                                    onSelectAnchor(fieldAnchor, entity.docId);
                                                }}
                                            >
                                                <rect
                                                    x={entity.x + 4}
                                                    y={fy}
                                                    width={entity.width - 8}
                                                    height={ROW_HEIGHT - 2}
                                                    rx={4}
                                                    fill={
                                                        isFieldSelected
                                                            ? 'color-mix(in srgb, var(--project-accent) 18%, transparent)'
                                                            : 'transparent'
                                                    }
                                                />
                                                <text
                                                    x={entity.x + 12}
                                                    y={fy + 15}
                                                    fill="var(--ui-fg)"
                                                    fontSize="11.5"
                                                    fontFamily="var(--font-mono)"
                                                >
                                                    {field.key ? `[${field.key.toUpperCase()}] ` : ''}
                                                    {field.name}
                                                    {field.nullable ? '?' : ''}
                                                </text>
                                                <text
                                                    x={entity.x + entity.width - 10}
                                                    y={fy + 15}
                                                    textAnchor="end"
                                                    fill="var(--ui-muted-fg)"
                                                    fontSize="11"
                                                    fontFamily="var(--font-mono)"
                                                >
                                                    {field.type || ''}
                                                </text>
                                            </g>
                                        );
                                    })}
                                </g>
                            );
                        })}
                    </svg>
                </div>
            )}

            {activeEntityObj && (
                <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--project-accent)]/40 bg-[var(--ui-card)] px-3 py-2 text-xs">
                    <div className="flex flex-wrap items-center gap-2">
                        <strong className="text-[var(--ui-fg)]">{selectedField || activeEntityObj.name}</strong>
                        {activeEntityObj.summary && (
                            <span className="text-[var(--ui-muted-fg)]">{activeEntityObj.summary}</span>
                        )}
                    </div>
                    <button
                        type="button"
                        onClick={() => onSelectDoc(activeEntityObj.docId)}
                        className="rounded border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2 py-1 font-medium text-[var(--project-accent)] hover:bg-[var(--ui-secondary)]"
                    >
                        定義元ドキュメント ({activeEntityObj.docId}) を開く
                    </button>
                </div>
            )}

            {crossLayerEdges.length > 0 && (
                <div
                    data-testid={`er-cross-layer-${layer}`}
                    className="rounded-lg border border-[var(--ui-border)] bg-[var(--ui-card)] p-3 text-xs"
                >
                    <div className="mb-1.5 flex items-center justify-between">
                        <strong className="text-[var(--ui-fg)]">クロスレイヤー参照 ({crossLayerEdges.length})</strong>
                        <button
                            type="button"
                            onClick={() => onSwitchLayer(layer === 'data' ? 'system' : 'data')}
                            className="text-[var(--project-accent)] underline"
                        >
                            {layer === 'data' ? 'システム構成レイヤーを見る →' : 'DB ER レイヤーを見る →'}
                        </button>
                    </div>
                    <ul className="flex flex-wrap gap-2">
                        {crossLayerEdges.map((edge) => (
                            <li
                                key={edge.id}
                                className="rounded border border-[var(--ui-border)] bg-[var(--ui-bg)] px-2 py-1 font-mono text-[11.5px] text-[var(--ui-fg)]"
                            >
                                {edge.from} ({edge.fromLayer}) → {edge.to} ({edge.toLayer})
                                {edge.label ? ` : ${edge.label}` : ''}
                            </li>
                        ))}
                    </ul>
                </div>
            )}
        </div>
    );
}
