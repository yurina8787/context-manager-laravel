import { useEffect, useRef, useState } from 'react';

export type Method = 'srcdoc' | 'route' | 'unsafe-control';

export const META_CSP = "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'none'";

// The meta tag only governs content parsed after it, so it has to be the first thing in the document.
export function withMetaCSP(html: string): string {
    const doctype = /^\s*<!doctype[^>]*>/i.exec(html)?.[0] ?? '<!doctype html>';
    const rest = html.slice(/^\s*<!doctype[^>]*>/i.exec(html)?.[0].length ?? 0);
    return `${doctype}<meta http-equiv="Content-Security-Policy" content="${META_CSP}">${rest}`;
}

interface Props {
    slug: string;
    html: string;
    method: Method;
}

export default function HtmlSandbox({ slug, html, method }: Props) {
    const started = useRef(performance.now());
    const [loadMs, setLoadMs] = useState<number | null>(null);

    // Restart the clock when the delivery method or document changes, so every load is timed the same way.
    useEffect(() => {
        started.current = performance.now();
        setLoadMs(null);
    }, [slug, method, html]);

    const onLoad = () => setLoadMs(Math.round((performance.now() - started.current) * 10) / 10);
    const common = { title: `html-${method}`, className: 'h-full w-full border-0 bg-white', onLoad } as const;

    return (
        <div
            className="flex h-full min-h-[320px] flex-col"
            data-testid="html-sandbox"
            data-method={method}
            data-load-ms={loadMs ?? ''}
        >
            {method === 'srcdoc' && (
                <iframe
                    key={`a-${slug}`}
                    data-testid="html-frame"
                    {...common}
                    sandbox="allow-scripts"
                    referrerPolicy="no-referrer"
                    srcDoc={withMetaCSP(html)}
                />
            )}
            {method === 'route' && (
                <iframe
                    key={`b-${slug}`}
                    data-testid="html-frame"
                    {...common}
                    sandbox="allow-scripts"
                    referrerPolicy="no-referrer"
                    src={`/spike/docs/${slug}/raw-html`}
                />
            )}
            {method === 'unsafe-control' && (
                <iframe
                    key={`c-${slug}`}
                    data-testid="html-frame"
                    {...common}
                    // negative control: deliberately unsafe, proves the attack harness can detect a successful attack
                    sandbox="allow-scripts allow-same-origin"
                    src={`/spike/docs/${slug}/unsafe-html`}
                />
            )}
        </div>
    );
}
