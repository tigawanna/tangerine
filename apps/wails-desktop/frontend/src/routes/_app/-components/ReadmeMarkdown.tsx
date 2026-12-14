import { Browser } from "@wailsio/runtime";
import DOMPurify from "dompurify";
import hljs from "highlight.js/lib/common";
import { marked } from "marked";
import type { MouseEvent } from "react";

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
  "[&_a]:cursor-pointer [&_a]:rounded-sm [&_a]:text-primary [&_a]:underline [&_a]:underline-offset-2 [&_a]:focus-visible:outline-2 [&_a]:focus-visible:outline-offset-2 [&_a]:focus-visible:outline-primary",
  "[&_strong]:font-medium [&_strong]:text-base-content",
  "[&_ul]:my-3 [&_ul]:list-disc [&_ul]:pl-5",
  "[&_ol]:my-3 [&_ol]:list-decimal [&_ol]:pl-5",
  "[&_li]:my-1",
  "[&_li::marker]:text-base-content/40",
  "[&_li:has(>input[type=checkbox])]:list-none",
  "[&_input[type=checkbox]]:mr-1.5 [&_input[type=checkbox]]:align-middle",
  "[&_code]:rounded-sm [&_code]:bg-base-300 [&_code]:px-1.5 [&_code]:py-0.5 [&_code]:text-[0.85em]",
  "[&_pre]:my-4 [&_pre]:overflow-x-auto [&_pre]:rounded-box [&_pre]:border [&_pre]:border-base-content/10 [&_pre]:bg-base-300 [&_pre]:p-4",
  "[&_pre_code]:bg-transparent [&_pre_code]:p-0",
  // highlight.js token names, mapped to theme tokens so every palette works.
  "[&_.hljs-comment]:text-base-content/40 [&_.hljs-comment]:italic [&_.hljs-quote]:text-base-content/40",
  "[&_.hljs-keyword]:text-primary [&_.hljs-literal]:text-primary [&_.hljs-type]:text-primary [&_.hljs-selector-tag]:text-primary",
  "[&_.hljs-string]:text-success [&_.hljs-regexp]:text-success [&_.hljs-addition]:text-success",
  "[&_.hljs-number]:text-warning [&_.hljs-attr]:text-warning [&_.hljs-attribute]:text-warning",
  "[&_.hljs-title]:text-secondary [&_.hljs-section]:text-secondary",
  "[&_.hljs-built_in]:text-accent [&_.hljs-symbol]:text-accent",
  "[&_.hljs-meta]:text-base-content/50 [&_.hljs-deletion]:text-error",
  "[&_blockquote]:my-4 [&_blockquote]:border-l-2 [&_blockquote]:border-base-content/20 [&_blockquote]:pl-4 [&_blockquote]:text-base-content/55",
  "[&_hr]:my-6 [&_hr]:border-base-content/10",
  "[&_img]:my-4 [&_img]:inline max-w-full [&_img]:rounded-box",
  "[&_table]:my-4 [&_table]:w-full [&_table]:text-left [&_table]:text-sm",
  "[&_th]:border-b [&_th]:border-base-content/15 [&_th]:py-2 [&_th]:pr-4 [&_th]:font-medium",
  "[&_td]:border-b [&_td]:border-base-content/10 [&_td]:py-2 [&_td]:pr-4",
  "[&_del]:text-base-content/50",
  "[&_details]:my-3 [&_details]:rounded-box [&_details]:border [&_details]:border-base-content/10 [&_details]:px-3 [&_details]:py-2",
  "[&_summary]:cursor-pointer [&_summary]:text-sm [&_summary]:font-medium",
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
 * GitHub README to safe HTML: marked parses GFM (tables, task lists,
 * strikethrough, bare autolinks) plus the inline HTML GitHub allows, then
 * DOMPurify strips scripts and unsafe URLs (a README is untrusted input), and
 * relative links/images are resolved against the repo page.
 */
function renderReadme(markdown: string, repoUrl: string): string {
  const html = marked.parse(markdown, { async: false, gfm: true });
  const parsed = new DOMParser().parseFromString(DOMPurify.sanitize(html), "text/html");
  for (const block of parsed.querySelectorAll("pre code")) {
    const code = block.textContent ?? "";
    const language = [...block.classList]
      .find((name) => name.startsWith("language-"))
      ?.slice("language-".length);
    // highlight.js's common bundle registers 37 languages up front (one
    // import, not one per language); anything else falls back to detection.
    const result =
      language && hljs.getLanguage(language)
        ? hljs.highlight(code, { language })
        : code.length <= 4000
          ? hljs.highlightAuto(code)
          : null;
    if (!result) continue;
    // hljs escapes the code and only emits spans: safe after sanitizing.
    block.innerHTML = result.value;
    block.classList.add("hljs");
  }
  for (const anchor of parsed.querySelectorAll("a[href]")) {
    anchor.setAttribute("href", resolveUrl(repoUrl, anchor.getAttribute("href") ?? "") ?? "");
    anchor.setAttribute("rel", "noreferrer");
  }
  for (const image of parsed.querySelectorAll("img[src]")) {
    image.setAttribute("src", resolveUrl(repoUrl, image.getAttribute("src") ?? "") ?? "");
    image.setAttribute("loading", "lazy");
  }
  return parsed.body.innerHTML;
}

/**
 * Renders a GitHub README. Links open in the OS browser (preventDefault also
 * keeps the WebView from navigating away from the app) and relative URLs
 * resolve against the repo page, which is where GitHub would point them.
 */
export function ReadmeMarkdown({ markdown, repoUrl }: { markdown: string; repoUrl: string }) {
  /** One click handler for the whole rendered block, instead of per link. */
  function openLink(event: MouseEvent<HTMLDivElement>) {
    const anchor = (event.target as Element | null)?.closest("a");
    if (!(anchor instanceof HTMLAnchorElement)) return;
    event.preventDefault();
    void Browser.OpenURL(anchor.href);
  }

  return (
    <div
      className={ReadmeProse}
      onClick={openLink}
      // Safe: the HTML went through DOMPurify in renderReadme.
      dangerouslySetInnerHTML={{ __html: renderReadme(markdown, repoUrl) }}
    />
  );
}
