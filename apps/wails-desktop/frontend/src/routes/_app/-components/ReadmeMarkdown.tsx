import { Browser } from "@wailsio/runtime";
import DOMPurify from "dompurify";
import hljs from "highlight.js/lib/common";
import { marked } from "marked";
import type { MouseEvent } from "react";

import { resolveTheme } from "@/lib/appearance/apply";
import { useAppearance } from "@/lib/appearance/store";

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
  "[&_img]:my-4 [&_img]:inline [&_img]:max-w-full [&_img]:rounded-box",
  "[&_video]:my-4 [&_video]:w-full [&_video]:max-w-full [&_video]:rounded-box [&_video]:bg-base-300",
  "[&_table]:my-4 [&_table]:w-full [&_table]:text-left [&_table]:text-sm",
  "[&_th]:border-b [&_th]:border-base-content/15 [&_th]:py-2 [&_th]:pr-4 [&_th]:font-medium",
  "[&_td]:border-b [&_td]:border-base-content/10 [&_td]:py-2 [&_td]:pr-4",
  "[&_del]:text-base-content/50",
  "[&_details]:my-3 [&_details]:rounded-box [&_details]:border [&_details]:border-base-content/10 [&_details]:px-3 [&_details]:py-2",
  "[&_summary]:cursor-pointer [&_summary]:text-sm [&_summary]:font-medium",
].join(" ");

/** Where a README's relative paths point, the way GitHub resolves them. */
type ReadmeUrlBases = {
  /** Repo page, for `#section` anchors: `https://github.com/o/r`. */
  page: string;
  /** Rendered files, for links: `https://github.com/o/r/blob/<branch>/`. */
  blob: string;
  /** Raw file bytes, for images: `https://raw.githubusercontent.com/o/r/<branch>/`. */
  raw: string;
};

/** GitHub's light/dark image variants, keyed by the README hint they use. */
type ReadmeColorScheme = "light" | "dark";

/**
 * Builds the bases relative README paths resolve against. `HEAD` stands in
 * when the default branch isn't known; both github.com and raw follow it.
 */
function readmeUrlBases(repoFullName: string, defaultBranch: string): ReadmeUrlBases {
  const branch = encodeURIComponent(defaultBranch || "HEAD");
  return {
    page: `https://github.com/${repoFullName}`,
    blob: `https://github.com/${repoFullName}/blob/${branch}/`,
    raw: `https://raw.githubusercontent.com/${repoFullName}/${branch}/`,
  };
}

/** True for URLs that carry their own scheme or host (`https:`, `data:`, `//cdn`). */
function isAbsoluteUrl(url: string): boolean {
  return /^[a-z][a-z\d+.-]*:/i.test(url) || url.startsWith("//");
}

/**
 * Resolve a README link. Relative paths are repo files, so they go to the
 * blob view (GitHub redirects directories to /tree); `/path` is repo-root
 * relative, as on GitHub, and bare `#anchors` stay on the repo page.
 */
function resolveReadmeLink(url: string, bases: ReadmeUrlBases): string {
  if (!url || isAbsoluteUrl(url)) return url;
  if (url.startsWith("#")) return `${bases.page}${url}`;
  try {
    return new URL(url.replace(/^\/+/, ""), bases.blob).toString();
  } catch {
    return url;
  }
}

/**
 * Resolve a README image to bytes the WebView can load: relative paths go to
 * raw.githubusercontent.com, and github.com `/blob/` URLs (an HTML page, not
 * an image) are switched to `/raw/`, as GitHub's own renderer does.
 */
function resolveReadmeImage(url: string, bases: ReadmeUrlBases): string {
  if (!url) return url;
  if (isAbsoluteUrl(url)) {
    return url.replace(/^(https:\/\/github\.com\/[^/]+\/[^/]+)\/blob\//, "$1/raw/");
  }
  try {
    return new URL(url.replace(/^\/+/, ""), bases.raw).toString();
  } catch {
    return url;
  }
}

/** The scheme a `#gh-dark-mode-only` / `#gh-light-mode-only` image is meant for. */
function imageColorScheme(src: string): ReadmeColorScheme | null {
  if (src.endsWith("#gh-dark-mode-only")) return "dark";
  if (src.endsWith("#gh-light-mode-only")) return "light";
  return null;
}

/**
 * `<picture>` with `prefers-color-scheme` sources would follow the OS, not the
 * app theme: pick the matching source's URL for the `<img>` and drop the rest.
 */
function pickPictureSource(
  picture: Element,
  scheme: ReadmeColorScheme,
  bases: ReadmeUrlBases,
): void {
  const sources = [...picture.querySelectorAll("source")];
  const match = sources.find((source) =>
    source.getAttribute("media")?.includes(`prefers-color-scheme: ${scheme}`),
  );
  const srcset = match?.getAttribute("srcset")?.trim().split(/\s+/)[0];
  const image = picture.querySelector("img");
  if (srcset && image) image.setAttribute("src", resolveReadmeImage(srcset, bases));
  for (const source of sources) source.remove();
}

/** File extensions the README renderer plays inline as `<video>`. */
const ReadmeVideoExtensions = /\.(mp4|m4v|webm|mov|ogv|ogg)$/i;

/** GitHub's upload host: a bare link to one of these on its own is a video on GitHub. */
const GitHubAttachmentUrl = /^https:\/\/github\.com\/user-attachments\/assets\/[\w-]+$/;

/** True when a URL's path (ignoring query and hash) ends in a video extension. */
function hasVideoExtension(url: string): boolean {
  return ReadmeVideoExtensions.test(url.split(/[?#]/)[0] ?? "");
}

/** An inline `<video>` the user starts, loading only metadata until then. */
function createReadmeVideo(document: Document, src: string): HTMLVideoElement {
  const video = document.createElement("video");
  video.src = src;
  video.controls = true;
  video.preload = "metadata";
  video.setAttribute("playsinline", "");
  return video;
}

/**
 * Turns video references into players, as GitHub does: `<video>` tags get
 * resolved sources, `![](clip.mp4)` images and links to video files become
 * players, and a bare `user-attachments` URL (GitHub's drag-and-drop upload,
 * which has no extension) does too.
 */
function embedReadmeVideos(parsed: Document, bases: ReadmeUrlBases): void {
  for (const video of parsed.querySelectorAll("video")) {
    for (const element of [video, ...video.querySelectorAll("source")]) {
      const src = element.getAttribute("src");
      if (src) element.setAttribute("src", resolveReadmeImage(src, bases));
    }
    const poster = video.getAttribute("poster");
    if (poster) video.setAttribute("poster", resolveReadmeImage(poster, bases));
    video.setAttribute("controls", "");
    video.setAttribute("preload", "metadata");
  }
  for (const image of parsed.querySelectorAll("img[src]")) {
    const src = image.getAttribute("src") ?? "";
    if (!hasVideoExtension(src)) continue;
    image.replaceWith(createReadmeVideo(parsed, src));
  }
  for (const anchor of parsed.querySelectorAll("a[href]")) {
    const href = anchor.getAttribute("href") ?? "";
    const isBareLink = anchor.textContent?.trim() === href;
    if (!hasVideoExtension(href) && !(isBareLink && GitHubAttachmentUrl.test(href))) continue;
    // The link itself was already resolved to the blob view; play the raw file.
    const src = href.replace(/^(https:\/\/github\.com\/[^/]+\/[^/]+)\/blob\//, "$1/raw/");
    anchor.replaceWith(createReadmeVideo(parsed, src));
  }
}

/**
 * GitHub README to safe HTML: marked parses GFM (tables, task lists,
 * strikethrough, bare autolinks) plus the inline HTML GitHub allows, then
 * DOMPurify strips scripts and unsafe URLs (a README is untrusted input).
 * Relative links/images are resolved the way GitHub resolves them, and
 * light/dark-only images follow the app theme.
 */
function renderReadme(markdown: string, bases: ReadmeUrlBases, scheme: ReadmeColorScheme): string {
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
    anchor.setAttribute("href", resolveReadmeLink(anchor.getAttribute("href") ?? "", bases));
    anchor.setAttribute("rel", "noreferrer");
  }
  for (const picture of parsed.querySelectorAll("picture")) {
    pickPictureSource(picture, scheme, bases);
  }
  for (const image of parsed.querySelectorAll("img[src]")) {
    const src = image.getAttribute("src") ?? "";
    const imageScheme = imageColorScheme(src);
    if (imageScheme && imageScheme !== scheme) {
      image.remove();
      continue;
    }
    image.setAttribute("src", resolveReadmeImage(src, bases));
    image.setAttribute("loading", "lazy");
  }
  embedReadmeVideos(parsed, bases);
  return parsed.body.innerHTML;
}

/**
 * Renders a GitHub README. Links open in the OS browser (preventDefault also
 * keeps the WebView from navigating away from the app) and relative URLs
 * resolve against the repo page, which is where GitHub would point them.
 */
export function ReadmeMarkdown({
  markdown,
  repoFullName,
  defaultBranch,
}: {
  markdown: string;
  repoFullName: string;
  defaultBranch: string;
}) {
  const appearance = useAppearance();
  const scheme: ReadmeColorScheme =
    resolveTheme({ state: appearance }) === "light" ? "light" : "dark";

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
      dangerouslySetInnerHTML={{
        __html: renderReadme(markdown, readmeUrlBases(repoFullName, defaultBranch), scheme),
      }}
    />
  );
}
