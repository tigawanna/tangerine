import { Check, Copy, Download, Monitor } from "lucide-react";
import { useState } from "react";

const RELEASES_URL = "https://github.com/tigawanna/tangerine/releases/latest";
const SCRIPTS_URL = "https://raw.githubusercontent.com/tigawanna/tangerine/main/scripts";

const platforms = [
  {
    id: "unix",
    label: "macOS / Linux",
    command: `curl -fsSL ${SCRIPTS_URL}/install.sh | sh`,
  },
  {
    id: "windows",
    label: "Windows",
    command: `irm ${SCRIPTS_URL}/install.ps1 | iex`,
  },
] as const;

type PlatformId = (typeof platforms)[number]["id"];

/** Install call to action for the Wails desktop app (apps/wails-desktop, scripts/install.*). */
export function LandingDesktopCta() {
  const [platformId, setPlatformId] = useState<PlatformId>("unix");
  const [copied, setCopied] = useState(false);
  const platform = platforms.find((p) => p.id === platformId) ?? platforms[0];

  async function copyCommand() {
    try {
      await navigator.clipboard.writeText(platform.command);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      // Clipboard blocked: the command is still selectable on screen.
    }
  }

  return (
    <section className="bg-landing-surface text-landing-fg" data-test="landing-desktop">
      <div className="landing-scroll-reveal mx-auto grid max-w-6xl gap-8 px-4 py-14 sm:px-6 md:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)] md:items-center md:gap-12 md:py-20">
        <div className="max-w-md">
          <p className="landing-display text-landing-amber inline-flex items-center gap-2 text-sm font-semibold tracking-[0.2em] uppercase">
            <Monitor className="size-4" aria-hidden />
            Desktop app
          </p>
          <h2 className="landing-display text-landing-fg mt-3 text-[clamp(1.6rem,3.6vw,2.4rem)] leading-[1.1] font-bold tracking-[-0.03em]">
            Tangerine, on your desktop.
          </h2>
          <p className="text-landing-fg-muted mt-3 text-base leading-7">
            A small native app with tabs and themes. Sign in with GitHub once and it stays signed
            in.
          </p>
        </div>

        <div className="border-landing-border bg-landing-surface-raised flex flex-col gap-3 rounded-xl border p-4">
          <div className="flex flex-wrap gap-2" role="tablist" aria-label="Your platform">
            {platforms.map((p) => (
              <button
                key={p.id}
                type="button"
                role="tab"
                aria-selected={p.id === platformId}
                onClick={() => {
                  setPlatformId(p.id);
                  setCopied(false);
                }}
                className={
                  p.id === platformId
                    ? "landing-cta-primary landing-cta-compact"
                    : "landing-cta-ghost landing-cta-compact"
                }
                data-test={`landing-desktop-platform-${p.id}`}
              >
                {p.label}
              </button>
            ))}
          </div>
          <div className="border-landing-border bg-landing-surface flex items-center gap-2 rounded-lg border px-3 py-2">
            <code className="text-landing-fg min-w-0 flex-1 text-sm break-all">
              {platform.command}
            </code>
            <button
              type="button"
              onClick={copyCommand}
              className="text-landing-fg-muted hover:text-landing-amber shrink-0 p-1"
              aria-label="Copy install command"
              data-test="landing-desktop-copy"
            >
              {copied ? (
                <Check className="size-4" aria-hidden />
              ) : (
                <Copy className="size-4" aria-hidden />
              )}
            </button>
          </div>
          <a
            href={RELEASES_URL}
            target="_blank"
            rel="noreferrer"
            className="text-landing-fg-muted hover:text-landing-amber inline-flex items-center gap-2 text-sm"
            data-test="landing-desktop-releases"
          >
            <Download className="size-4" aria-hidden />
            Or download a build from GitHub releases
          </a>
        </div>
      </div>
    </section>
  );
}
