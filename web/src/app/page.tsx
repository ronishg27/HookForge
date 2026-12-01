export default function Home() {
    return (
        <main className="flex min-h-screen flex-col items-center justify-center px-6 py-24">
            <div className="mx-auto max-w-3xl text-center">
                <p className="mb-6 text-sm font-medium tracking-widest text-neutral-500 uppercase">
                    Webhook Infrastructure Platform
                </p>

                <h1 className="text-5xl font-bold tracking-tight sm:text-7xl">
                    HookForge
                </h1>

                <p className="mt-8 text-lg leading-8 text-neutral-600">
                    Reliable webhook infrastructure for developers. Manage
                    endpoints, deliver events, monitor delivery attempts, and
                    replay failed deliveries from one platform.
                </p>

                <p className="mt-10 text-sm text-neutral-500">
                    Built for reliable event delivery.
                </p>
            </div>
        </main>
    );
}
