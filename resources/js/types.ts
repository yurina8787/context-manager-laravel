export type User = {
    id: number;
    name: string;
    email: string;
    system_role: 'admin' | 'member';
    status: 'active' | 'pending' | 'suspended';
    suspended_at: string | null;
    created_at: string;
};

export type SharedProps = {
    name: string;
    status: string | null;
    auth: { user: User | null; permissions: { admin: boolean } };
};

export type Project = {
    id: number;
    slug: string;
    name: string;
    description: string | null;
    accent_color: string;
    archived_at?: string | null;
    last_synced_at?: string | null;
    github_repo?: string | null;
};

export type ProjectSummary = Project & {
    role: string;
};

export type AdminProject = Project & {
    git_export_path: string | null;
    git_branch: string | null;
};

export type ProjectMember = {
    id: number;
    user_id: number;
    name: string;
    email: string;
    role: string;
};

export type DocumentRecord = {
    id: number;
    project_id: number;
    slug: string;
    title: string;
    summary: string;
    category: string;
    status: string;
    format: 'markdown' | 'html';
    tags: string[] | null;
    evidence: string[] | null;
    body: string;
    created_by_user_id: number;
    created_by_name: string;
    updated_by_user_id: number;
    updated_by_name: string;
    created_at: string;
    updated_at: string;
};

export type SimulationRecord = {
    id: number;
    project_id: number;
    slug: string;
    title: string;
    summary: string;
    format: 'markdown' | 'html';
    body: string;
    expires_at: string;
    promoted_document_id: number | null;
    promoted_at: string | null;
    created_by_user_id: number;
    created_by_name: string;
    updated_by_user_id: number;
    updated_by_name: string;
    created_at: string;
    updated_at: string;
};

export type CommentRecord = {
    id: number;
    project_id: number;
    document_id: number;
    anchor_node: string | null;
    body: string;
    resolved_at: string | null;
    resolved_by_user_id: number | null;
    created_by_user_id: number;
    created_by_name: string;
    updated_by_user_id: number;
    updated_by_name: string;
    created_at: string;
    updated_at: string;
};

export type TaskStatus = 'backlog' | 'todo' | 'in_progress' | 'review' | 'done';

export type TaskSource = 'manual' | 'github_issue' | 'github_pr';

export type TaskRecord = {
    id: number;
    project_id: number;
    title: string;
    description: string;
    status: TaskStatus;
    source: TaskSource;
    external_number: number | null;
    external_url: string | null;
    linked_doc_id: number | null;
    linked_node: string | null;
    assignee_user_id: number | null;
    position: number;
    linked_doc_slug: string | null;
    linked_doc_title: string | null;
    assignee_name: string | null;
    created_by_user_id: number;
    created_by_name: string;
    updated_by_user_id: number;
    updated_by_name: string;
    created_at: string;
    updated_at: string;
};

export type EntityField = {
    name: string;
    logicalName?: string;
    type?: string;
    key?: string;
    nullable: boolean;
    references?: string;
    description?: string;
};

export type EntityRelation = {
    to: string;
    label?: string;
    cardinality?: string;
};

export type PositionedEntity = {
    name: string;
    kind: 'table' | 'view' | 'service' | 'stream';
    layer: 'data' | 'system';
    logicalName?: string;
    summary?: string;
    docId: string;
    fields: EntityField[];
    relations: EntityRelation[];
    x: number;
    y: number;
    width: number;
    height: number;
    column: number;
    row: number;
};

export type AtlasEdge = {
    id: string;
    from: string;
    to: string;
    label: string;
    cardinality?: string;
    broken: boolean;
    crossLayer: boolean;
    fromLayer?: 'data' | 'system';
    toLayer?: 'data' | 'system';
    fromDocId: string;
    toDocId?: string;
};

export type AtlasLayerGraph = {
    layer: 'data' | 'system';
    entities: PositionedEntity[];
    edges: AtlasEdge[];
    canvas: { width: number; height: number };
};

export type AtlasDiagnostic = {
    kind: string;
    severity: 'warning' | 'error';
    message: string;
    docId?: string;
    target?: string;
};

export type AtlasDocument = {
    id: string;
    title: string;
    summary?: string;
    category: string;
    status: string;
    format: string;
    tags: string[];
    evidence: string[];
    body: string;
    wikiLinks: string[];
};

export type AtlasGraph = {
    entities: PositionedEntity[];
    edges: AtlasEdge[];
    layers: {
        data: AtlasLayerGraph;
        system: AtlasLayerGraph;
    };
    backlinksByDoc: Record<string, string[]>;
    connectedDocIds: Record<string, string[]>;
    diagnostics: AtlasDiagnostic[];
    canvas: { width: number; height: number };
};

export type AtlasSnapshot = {
    project: { id: number; slug: string; name: string; accentColor?: string };
    documents: AtlasDocument[];
    atlas: AtlasGraph;
    warnings: AtlasDiagnostic[];
    generatedAt: string;
};

// What an administrator sees once after issuing an invitation or recovery link.
export type Disclosure = {
    url: string;
    guidance: string;
    code?: string;
    email?: string;
    user?: string;
    expires_at: string;
};

export type FocusHighlightEvent = {
    projectSlug: string;
    docId: string;
    view: 'document' | 'diagram' | 'data' | 'system' | 'tasks';
    targets: string[];
    message: string;
    ttlSeconds: number;
    actorName: string;
    expiresAt: string;
    issuedAt: string;
};

export type PersonalAccessTokenRecord = {
    id: number;
    user_id: number;
    name: string;
    token_prefix: string;
    scopes: string[];
    project_ids: number[];
    expires_at: string | null;
    last_used_at: string | null;
    revoked_at: string | null;
    created_at: string;
    updated_at: string;
};
