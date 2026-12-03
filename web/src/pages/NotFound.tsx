import { Link } from "react-router";

export function NotFound({ what = "page" }: { what?: string }) {
  return (
    <div className="mx-auto max-w-[440px] px-6 py-24 text-center">
      <p className="font-display text-[34px] leading-tight font-semibold tracking-[-0.035em]">This {what} isn't here</p>
      <p className="mt-2 text-ink-2">The link may be broken, or it was removed.</p>
      <Link to="/explore" className="btn-primary mt-6 inline-grid h-11 place-items-center rounded-full px-6">
        Go to Explore
      </Link>
    </div>
  );
}
