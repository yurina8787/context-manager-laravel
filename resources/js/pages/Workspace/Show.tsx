import { Head, router } from '@inertiajs/react';
import { useState } from 'react';
import type { ReactNode } from 'react';

import HtmlSandbox from '../../components/HtmlSandbox';
import type { Method } from '../../components/HtmlSandbox';
import WorkspaceLayout from '../../layouts/WorkspaceLayout';

interface Doc {
    slug: string;
    title: string;
    format: 'markdown' | 'html';
    content: string;
}

interface Props {
    doc: Doc;
    stats?: { tick: number; registrationMode: string };
}

const METHODS: { value: Method; label: string }[] = [
    { value: 'srcdoc', label: 'A: srcDoc + meta CSP' },
    { value: 'route', label: 'B: dedicated route + CSP header' },
    { value: 'unsafe-control', label: 'control: same-origin, no CSP (unsafe)' },
];

// Page component state is reset by every Inertia visit (only the layout survives), so the choice is kept here.
let preferredMethod: Method = 'srcdoc';

function initialMethod(): Method {
    const requested = new URLSearchParams(window.location.search).get('method');
    return METHODS.some((m) => m.value === requested) ? (requested as Method) : preferredMethod;
}

export default function Show({ doc, stats }: Props) {
    const [method, setMethod] = useState<Method>(initialMethod);

    return (
        <>
            <Head title={doc.title} />
            <div className="flex h-full flex-col gap-2 p-3">
                <div className="flex flex-wrap items-center gap-3">
                    <h1 className="text-base font-semibold" data-testid="doc-title">
                        {doc.title}
                    </h1>
                    <span data-testid="doc-format" className="rounded bg-gray-100 px-2 text-xs">
                        {doc.format}
                    </span>
                    <button
                        type="button"
                        data-testid="partial-reload"
                        className="rounded border border-gray-300 px-2 py-0.5 hover:bg-gray-50"
                        onClick={() => router.reload({ only: ['stats'] })}
                    >
                        Reload stats (partial)
                    </button>
                    <span data-testid="stats-tick">{stats ? stats.tick : 'n/a'}</span>
                </div>

                {doc.format === 'html' ? (
                    <>
                        <fieldset className="flex flex-wrap gap-3" data-testid="method-picker">
                            {METHODS.map((m) => (
                                <label key={m.value} className="flex items-center gap-1">
                                    <input
                                        type="radio"
                                        name="method"
                                        value={m.value}
                                        checked={method === m.value}
                                        onChange={() => {
                                            preferredMethod = m.value;
                                            setMethod(m.value);
                                        }}
                                    />
                                    {m.label}
                                </label>
                            ))}
                        </fieldset>
                        <div className="min-h-0 flex-1">
                            <HtmlSandbox slug={doc.slug} html={doc.content} method={method} />
                        </div>
                    </>
                ) : (
                    <pre data-testid="markdown-body" className="whitespace-pre-wrap">
                        {doc.content}
                    </pre>
                )}
            </div>
        </>
    );
}

Show.layout = (page: ReactNode) => <WorkspaceLayout>{page}</WorkspaceLayout>;
