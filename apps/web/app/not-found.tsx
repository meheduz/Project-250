import Link from "next/link";
import { buttonBase, buttonStyles, eyebrowStyle } from "../lib/styles";

export default function NotFound() {
  return (
    <main className="grid min-h-screen place-items-center px-4 py-16 text-center">
      <div>
        <p className={eyebrowStyle}>404</p>
        <h1 className="mt-2 text-2xl font-extrabold text-slate-900 sm:text-3xl">Page not found</h1>
        <p className="mt-2 text-sm text-slate-500">This page does not exist yet.</p>
        <Link
          href="/dashboard"
          className={`mt-6 ${buttonBase} ${buttonStyles.primary}`}
        >
          Back to dashboard
        </Link>
      </div>
    </main>
  );
}
