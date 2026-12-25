import Link from "next/link";

export default function NotFound() {
  return (
    <main className="mx-auto max-w-xl space-y-3 px-6 py-24">
      <h1>There is no page here</h1>
      <p>The address may be mistyped, or the page may have moved.</p>
      <Link href="/" className="link">
        Go to your workspace
      </Link>
    </main>
  );
}
