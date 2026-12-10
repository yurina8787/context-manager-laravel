import { Head } from '@inertiajs/react';
import type { ReactNode } from 'react';

import WorkspaceLayout from '../../layouts/WorkspaceLayout';

export default function About() {
    return (
        <>
            <Head title="About" />
            <div className="p-3" data-testid="about-body">
                A second page that shares the persistent workspace layout.
            </div>
        </>
    );
}

About.layout = (page: ReactNode) => <WorkspaceLayout>{page}</WorkspaceLayout>;
