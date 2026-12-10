// toJSON() output, passed through useHttp as opaque form data.
export type Credential = { [key: string]: string | boolean | string[] | Credential };

export async function createPasskey(options: { publicKey: PublicKeyCredentialCreationOptionsJSON }) {
    const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(options.publicKey);
    const credential = await navigator.credentials.create({ publicKey });

    if (!(credential instanceof PublicKeyCredential)) {
        throw new Error('パスキーを作成できませんでした。');
    }

    return credential.toJSON() as unknown as Credential;
}

export async function getPasskey(options: { publicKey: PublicKeyRequestOptionsJSON }) {
    const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(options.publicKey);
    const credential = await navigator.credentials.get({ publicKey });

    if (!(credential instanceof PublicKeyCredential)) {
        throw new Error('パスキーを取得できませんでした。');
    }

    return credential.toJSON() as unknown as Credential;
}

type PublicKeyRequestOptionsJSON = PublicKeyCredentialRequestOptionsJSON;

// Reads the message the server sent with a failed JSON request.
export function messageOf(error: unknown): string {
    if (error && typeof error === 'object' && 'response' in error) {
        const response = (error as { response: { data?: string } }).response;
        try {
            return (JSON.parse(response.data ?? '{}') as { message?: string }).message ?? '処理に失敗しました。';
        } catch {
            return '処理に失敗しました。';
        }
    }

    return error instanceof Error ? error.message : '問題が発生しました。';
}
