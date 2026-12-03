import { Fragment } from "react";
import { Link } from "react-router";

// Caption turns #tags into search links and @names into profile links.
export function Caption({ text }: { text: string }) {
  const parts = text.split(/([#@][\p{L}\p{N}_.]+)/u);
  return (
    <>
      {parts.map((p, i) => {
        if (p.startsWith("#") && p.length > 1)
          return (
            <Link key={i} to={`/explore?q=${encodeURIComponent(p)}`} className="font-medium text-cobalt hover:underline">
              {p}
            </Link>
          );
        if (p.startsWith("@") && p.length > 1)
          return (
            <Link key={i} to={`/${p.slice(1).replace(/\.$/, "")}`} className="font-medium text-cobalt hover:underline">
              {p}
            </Link>
          );
        return <Fragment key={i}>{p}</Fragment>;
      })}
    </>
  );
}
