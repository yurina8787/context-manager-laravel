export interface CeremonyTimings {
    challengeMs: number;
    authenticatorMs: number;
    verifyMs: number;
}

declare global {
    interface Window {
        __passkeyTimings?: Record<string, CeremonyTimings>;
    }
}

export function recordTimings(ceremony: string, timings: CeremonyTimings) {
    window.__passkeyTimings = { ...window.__passkeyTimings, [ceremony]: timings };
}

// toJSON() output, passed through useHttp as opaque form data.
export type Credential = { [key: string]: string | boolean | string[] | Credential };

export async function createPasskey(options: { publicKey: PublicKeyCredentialCreationOptionsJSON }) {
    const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(options.publicKey);
    const credential = await navigator.credentials.create({ publicKey });

    if (!(credential instanceof PublicKeyCredential)) {
        throw new Error('No passkey was created.');
    }

    return credential.toJSON() as unknown as Credential;
}

export async function getPasskey(options: { publicKey: PublicKeyCredentialRequestOptionsJSON }) {
    const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(options.publicKey);
    const credential = await navigator.credentials.get({ publicKey });

    if (!(credential instanceof PublicKeyCredential)) {
        throw new Error('No passkey was returned.');
    }

    return credential.toJSON() as unknown as Credential;
}

export function messageOf(error: unknown): string {
    if (error && typeof error === 'object' && 'response' in error) {
        const response = (error as { response: { data?: string } }).response;
        try {
            return (JSON.parse(response.data ?? '{}') as { message?: string }).message ?? 'Request failed.';
        } catch {
            return 'Request failed.';
        }
    }

    return error instanceof Error ? error.message : 'Something went wrong.';
}
