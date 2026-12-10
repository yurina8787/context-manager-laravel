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
