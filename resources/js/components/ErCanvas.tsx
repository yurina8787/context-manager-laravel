import { useEffect, useRef, useState } from 'react';
import type { PointerEvent } from 'react';

interface View {
    x: number;
    y: number;
    k: number;
}

const MIN_K = 0.25;
const MAX_K = 3;
const INITIAL: View = { x: 0, y: 0, k: 1 };

const ENTITIES = [
    { id: 'users', x: 30, y: 30, fields: ['id', 'name', 'email'] },
    { id: 'documents', x: 220, y: 30, fields: ['id', 'slug', 'format', 'user_id'] },
    { id: 'tags', x: 30, y: 190, fields: ['id', 'label'] },
    { id: 'document_tags', x: 220, y: 190, fields: ['document_id', 'tag_id'] },
];
const RELATIONS: [string, string][] = [
    ['users', 'documents'],
    ['documents', 'document_tags'],
    ['tags', 'document_tags'],
];
const W = 140;
const rowHeight = 18;
const height = (fields: string[]) => 28 + fields.length * rowHeight;

export default function ErCanvas() {
    const [view, setView] = useState<View>(INITIAL);
    const svgRef = useRef<SVGSVGElement>(null);
    const pan = useRef<{ x: number; y: number; origin: View } | null>(null);

    function zoomAt(factor: number, cx: number, cy: number) {
        setView((v) => {
            const k = Math.min(MAX_K, Math.max(MIN_K, v.k * factor));
            const ratio = k / v.k;
            return { k, x: cx - (cx - v.x) * ratio, y: cy - (cy - v.y) * ratio };
        });
    }

    useEffect(() => {
        const svg = svgRef.current;
        if (!svg) return;
        // React registers wheel listeners as passive, so preventDefault has to be attached by hand
        const onWheel = (event: WheelEvent) => {
            event.preventDefault();
            const rect = svg.getBoundingClientRect();
            zoomAt(event.deltaY < 0 ? 1.1 : 1 / 1.1, event.clientX - rect.left, event.clientY - rect.top);
        };
        svg.addEventListener('wheel', onWheel, { passive: false });
        return () => svg.removeEventListener('wheel', onWheel);
    }, []);

    function onPointerDown(event: PointerEvent<SVGSVGElement>) {
        event.currentTarget.setPointerCapture(event.pointerId);
        pan.current = { x: event.clientX, y: event.clientY, origin: view };
    }

    function onPointerMove(event: PointerEvent<SVGSVGElement>) {
        if (!pan.current) return;
        const { x, y, origin } = pan.current;
        setView({ ...origin, x: origin.x + event.clientX - x, y: origin.y + event.clientY - y });
    }

    function onPointerEnd(event: PointerEvent<SVGSVGElement>) {
        if (!pan.current) return;
        pan.current = null;
        event.currentTarget.releasePointerCapture(event.pointerId);
    }

    const centerOf = (id: string) => {
        const e = ENTITIES.find((entity) => entity.id === id)!;
        return { x: e.x + W / 2, y: e.y + height(e.fields) / 2 };
    };

    return (
        <div className="flex h-full flex-col" data-testid="er-canvas">
            <div className="flex items-center gap-2 border-b border-gray-200 px-2 py-1 text-xs">
                <button
                    type="button"
                    aria-label="Zoom out"
                    data-testid="er-zoom-out"
                    className="rounded border border-gray-300 px-2 hover:bg-gray-50"
                    onClick={() => zoomAt(1 / 1.25, 100, 100)}
                >
                    −
                </button>
                <button
                    type="button"
                    aria-label="Zoom in"
                    data-testid="er-zoom-in"
                    className="rounded border border-gray-300 px-2 hover:bg-gray-50"
                    onClick={() => zoomAt(1.25, 100, 100)}
                >
                    +
                </button>
                <button
                    type="button"
                    data-testid="er-reset"
                    className="rounded border border-gray-300 px-2 hover:bg-gray-50"
                    onClick={() => setView(INITIAL)}
                >
                    reset
                </button>
                <span
                    data-testid="er-state"
                    data-zoom={view.k.toFixed(3)}
                    data-x={Math.round(view.x)}
                    data-y={Math.round(view.y)}
                    className="ml-auto text-gray-500 tabular-nums"
                >
                    {Math.round(view.k * 100)}% · {Math.round(view.x)},{Math.round(view.y)}
                </span>
            </div>
            <svg
                ref={svgRef}
                data-testid="er-svg"
                role="img"
                aria-label="Entity relationship canvas"
                className="min-h-0 flex-1 cursor-grab touch-none bg-gray-50 select-none active:cursor-grabbing"
                width="100%"
                onPointerDown={onPointerDown}
                onPointerMove={onPointerMove}
                onPointerUp={onPointerEnd}
                onPointerCancel={onPointerEnd}
            >
                <g transform={`translate(${view.x} ${view.y}) scale(${view.k})`}>
                    {RELATIONS.map(([from, to]) => {
                        const a = centerOf(from);
                        const b = centerOf(to);
                        return (
                            <line
                                key={from + to}
                                x1={a.x}
                                y1={a.y}
                                x2={b.x}
                                y2={b.y}
                                stroke="#9ca3af"
                                strokeWidth={1.5}
                            />
                        );
                    })}
                    {ENTITIES.map((entity) => (
                        <g key={entity.id} transform={`translate(${entity.x} ${entity.y})`}>
                            <rect width={W} height={height(entity.fields)} rx={6} fill="white" stroke="#374151" />
                            <text x={8} y={18} fontSize={12} fontWeight={600}>
                                {entity.id}
                            </text>
                            {entity.fields.map((field, i) => (
                                <text key={field} x={8} y={40 + i * rowHeight} fontSize={11} fill="#4b5563">
                                    {field}
                                </text>
                            ))}
                        </g>
                    ))}
                </g>
            </svg>
        </div>
    );
}
