import { useRef } from 'react';
import type { KeyboardEvent, PointerEvent } from 'react';

interface Props {
    side: 'left' | 'right';
    width: number;
    disabled: boolean;
    onResize: (width: number) => void;
    onReset: () => void;
}

const KEY_STEP = 16;

export default function Splitter({ side, width, disabled, onResize, onReset }: Props) {
    const drag = useRef<{ startX: number; startWidth: number } | null>(null);
    // dragging the left splitter right grows the left pane; dragging the right splitter right shrinks the right pane
    const direction = side === 'left' ? 1 : -1;

    function onPointerDown(event: PointerEvent<HTMLDivElement>) {
        if (disabled || event.button !== 0) return;
        event.currentTarget.setPointerCapture(event.pointerId);
        drag.current = { startX: event.clientX, startWidth: width };
    }

    function onPointerMove(event: PointerEvent<HTMLDivElement>) {
        if (!drag.current) return;
        onResize(drag.current.startWidth + (event.clientX - drag.current.startX) * direction);
    }

    function onPointerEnd(event: PointerEvent<HTMLDivElement>) {
        if (!drag.current) return;
        drag.current = null;
        event.currentTarget.releasePointerCapture(event.pointerId);
    }

    function onKeyDown(event: KeyboardEvent<HTMLDivElement>) {
        if (disabled) return;
        if (event.key === 'ArrowLeft') onResize(width - KEY_STEP * direction);
        else if (event.key === 'ArrowRight') onResize(width + KEY_STEP * direction);
        else if (event.key === 'Enter') onReset();
        else return;
        event.preventDefault();
    }

    return (
        <div
            role="separator"
            aria-orientation="vertical"
            aria-label={`Resize ${side} pane`}
            aria-disabled={disabled}
            aria-valuenow={width}
            data-testid={`splitter-${side}`}
            data-disabled={disabled}
            tabIndex={disabled ? -1 : 0}
            className={`h-full touch-none bg-gray-200 transition-colors select-none ${
                disabled ? 'cursor-default' : 'cursor-col-resize hover:bg-blue-400 focus-visible:bg-blue-500'
            }`}
            onPointerDown={onPointerDown}
            onPointerMove={onPointerMove}
            onPointerUp={onPointerEnd}
            onPointerCancel={onPointerEnd}
            onDoubleClick={() => !disabled && onReset()}
            onKeyDown={onKeyDown}
        />
    );
}
