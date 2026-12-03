import { Link } from "react-router";

export function NotFound({ what = "page" }: { what?: string }) {
  return (
    <div className="mx-auto max-w-[440px] px-6 py-24 text-center">
      <p className="font-display text-[30px] font-semibold tracking-[-0.02em]">This {what} isn't here</p>
      <p className="mt-2 text-ink-2">The link may be broken, or it was removed.</p>
      <Link to="/explore" className="mt-6 inline-grid h-11 place-items-center rounded-full bg-cobalt px-6 font-semibold text-white hover:bg-cobalt-2">
        Go to Explore
      </Link>
    </div>
  );
}
