import { Browser } from "@wailsio/runtime";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";

/**
 * README prose. No typography plugin in this app, so each element gets its
 * own theme-token classes here; the scale is quiet and the headings keep the
 * app's serif voice.
 */
const ReadmeProse = [
  "text-sm leading-relaxed text-base-content/75",
  "[&_h1]:mt-8 [&_h1]:mb-3 [&_h1]:font-serif [&_h1]:text-2xl [&_h1]:text-base-content",
  "[&_h2]:mt-8 [&_h2]:mb-3 [&_h2]:font-serif [&_h2]:text-xl [&_h2]:text-base-content",
  "[&_h3]:mt-6 [&_h3]:mb-2 [&_h3]:text-base [&_h3]:font-medium [&_h3]:text-base-content",
  "[&_h4]:mt-5 [&_h4]:mb-2 [&_h4]:text-sm [&_h4]:font-medium [&_h4]:text-base-content",
  "[&_p]:my-3",
  "[&_a]:rounded-sm [&_a]:text-primary [&_a]:underline [&_a]:underline-offset-2 [&_a]:focus-visible:outline-2 [&_a]:focus-visible:outline-offset-2 [&_a]:focus-visible:outline-primary",
  "[&_strong]:font-medium [&_strong]:text-base-content",
  "[&_ul]:my-3 [&_ul]:list-disc [&_ul]:pl-5",
  "[&_ol]:my-3 [&_ol]:list-decimal [&_ol]:pl-5",
  "[&_li]:my-1",
  "[&_li::marker]:text-base-content/40",
  "[&_code]:rounded-sm [&_code]:bg-base-300 [&_code]:px-1.5 [&_code]:py-0.5 [&_code]:text-[0.85em]",
  "[&_pre]:my-4 [&_pre]:overflow-x-auto [&_pre]:rounded-box [&_pre]:bg-base-300 [&_pre]:p-4",
  "[&_pre_code]:bg-transparent [&_pre_code]:p-0",
  "[&_blockquote]:my-4 [&_blockquote]:border-l-2 [&_blockquote]:border-base-content/20 [&_blockquote]:pl-4 [&_blockquote]:text-base-content/55",
  "[&_hr]:my-6 [&_hr]:border-base-content/10",
  "[&_img]:my-4 [&_img]:max-w-full [&_img]:rounded-box",
  "[&_table]:my-4 [&_table]:w-full [&_table]:text-left [&_table]:text-sm",
  "[&_th]:border-b [&_th]:border-base-content/15 [&_th]:py-2 [&_th]:pr-4 [&_th]:font-medium",
  "[&_td]:border-b [&_td]:border-base-content/10 [&_td]:py-2 [&_td]:pr-4",
].join(" ");

/** Resolve a README-relative link or image against the repo's GitHub page. */
function resolveUrl(base: string, url: string | undefined): string | undefined {
  if (!url) {
    return url;
  }
  try {
    return new URL(url, base).toString();
  } catch {
    return url;
  }
}

/**
 * Renders a GitHub README. Links open in the OS browser (preventDefault also
 * keeps the WebView from navigating away from the app) and relative URLs
 * resolve against the repo page, which is where GitHub would point them.
 */
export function ReadmeMarkdown({ markdown, repoUrl }: { markdown: string; repoUrl: string }) {
  return (
    <div className={ReadmeProse}>
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={{
          a: ({ href, children }) => (
            <a
              href={resolveUrl(repoUrl, href)}
              onClick={(event) => {
                event.preventDefault();
                const url = resolveUrl(repoUrl, href);
                if (url) {
                  void Browser.OpenURL(url);
                }
              }}
            >
              {children}
            </a>
          ),
          img: ({ src, alt }) => (
            <img src={resolveUrl(repoUrl, src)} alt={alt ?? ""} loading="lazy" />
          ),
        }}
      >
        {markdown}
      </ReactMarkdown>
    </div>
  );
}
