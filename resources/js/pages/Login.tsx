import { Form, Head } from '@inertiajs/react';

export default function Login() {
    return (
        <>
            <Head title="Log in" />
            <Form action="/login" method="post" className="mx-auto mt-24 flex w-72 flex-col gap-3">
                {({ errors, processing }) => (
                    <>
                        <input
                            name="email"
                            type="email"
                            placeholder="email"
                            className="rounded border border-gray-300 px-2 py-1"
                        />
                        <input
                            name="password"
                            type="password"
                            placeholder="password"
                            className="rounded border border-gray-300 px-2 py-1"
                        />
                        {errors.email && <p role="alert">{errors.email}</p>}
                        <button
                            type="submit"
                            disabled={processing}
                            className="rounded bg-gray-900 px-3 py-1 text-white"
                        >
                            Log in
                        </button>
                    </>
                )}
            </Form>
        </>
    );
}
