import type { AtlasSnapshot, DocumentRecord, TaskStatus } from '../../types';
import { extractMermaidBlocks } from './MarkdownStage';

/** The Kanban columns, left to right. */
export const TASK_COLUMNS: Array<{ status: TaskStatus; label: string }> = [
    { status: 'backlog', label: 'Backlog' },
    { status: 'todo', label: 'Todo' },
    { status: 'in_progress', label: 'In Progress' },
    { status: 'review', label: 'Review' },
    { status: 'done', label: 'Done' },
];

/** Which ER layer, if any, has an entity (or `Entity.field`) named by a task's linked node. */
export function erLayerOf(atlas: AtlasSnapshot, node: string): 'data' | 'system' | null {
    const target = node.trim().toLowerCase();
    if (!target) {
        return null;
    }
    for (const layer of ['data', 'system'] as const) {
        const hit = atlas.atlas.layers[layer].entities.some((entity) => {
            const name = entity.name.toLowerCase();
            return name === target || target.startsWith(`${name}.`);
        });
        if (hit) {
            return layer;
        }
    }
    return null;
}

const ARROW = /\s*(?:-->|---|-\.->|==>|--)\s*/;

/** Node names a Mermaid diagram declares: state ids and flowchart ids or labels. */
function mermaidNodes(code: string): string[] {
    const names = new Set<string>();
    for (const raw of code.split('\n')) {
        const line = raw.trim();
        if (
            !line ||
            line.startsWith('%%') ||
            /^(stateDiagram|flowchart|graph|sequenceDiagram|classDiagram)/.test(line)
        ) {
            continue;
        }
        for (const part of line.split(ARROW)) {
            const beforeLabel = part.split(':')[0]?.trim() ?? '';
            if (!beforeLabel || beforeLabel === '[*]') {
                continue;
            }
            const match = beforeLabel.match(/^([\p{L}\p{N}_]+)\s*(?:[[({]+\s*([^\])}]+?)\s*[\])}]+)?/u);
            if (!match) {
                continue;
            }
            const [, id, label] = match;
            if (['state', 'direction', 'subgraph', 'end', 'note', 'participant', 'actor'].includes(id)) {
                continue;
            }
            names.add(label ? label.replace(/^["']|["']$/g, '') : id);
        }
    }
    return [...names];
}

/** Suggestions for a task's linked node: ER entities, their fields, and diagram nodes. */
export function nodeSuggestions(atlas: AtlasSnapshot, documents: DocumentRecord[]): string[] {
    const out = new Set<string>();
    for (const layer of ['data', 'system'] as const) {
        for (const entity of atlas.atlas.layers[layer].entities) {
            out.add(entity.name);
            for (const field of entity.fields) {
                out.add(`${entity.name}.${field.name}`);
            }
        }
    }
    for (const doc of documents) {
        if (doc.format !== 'markdown') {
            continue;
        }
        for (const block of extractMermaidBlocks(doc.body)) {
            for (const name of mermaidNodes(block.code)) {
                out.add(name);
            }
        }
    }
    return [...out].slice(0, 200);
}

/** The link to open for a GitHub card, only when it is plain https. */
export function safeExternalUrl(url: string | null): string | null {
    if (!url) {
        return null;
    }
    try {
        const parsed = new URL(url);
        return parsed.protocol === 'https:' ? parsed.href : null;
    } catch {
        return null;
    }
}
