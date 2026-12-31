import { AppConfig } from "@/utils/system";
import { Check, Copy, Download, Monitor } from "lucide-react";
import { useState } from "react";

const SCRIPTS_URL = "https://raw.githubusercontent.com/tigawanna/tangerine/main/scripts";

const INSTALLER_REPO = "https://github.com/tigawanna/app-installer";
const INSTALLER_FILES = `${INSTALLER_REPO}/releases/latest/download`;

/** App Installer: a small program that installs, updates and removes the desktop apps. */
const installers = [
  { id: "windows", label: "Windows", href: `${INSTALLER_FILES}/app-installer-windows-amd64.exe` },
  { id: "macos", label: "macOS", href: `${INSTALLER_FILES}/app-installer-darwin-universal.zip` },
  { id: "linux", label: "Linux", href: `${INSTALLER_FILES}/app-installer-linux-amd64` },
] as const;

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
    <section
      id="desktop"
      className="bg-landing-surface text-landing-fg scroll-mt-8"
      data-test="landing-desktop"
    >
      <div className="landing-scroll-reveal mx-auto grid max-w-6xl gap-8 px-4 py-14 sm:px-6 md:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)] md:items-center md:gap-12 md:py-20">
        <div className="max-w-md">
          <p className="landing-display text-landing-amber inline-flex items-center gap-2 text-sm font-semibold tracking-[0.2em] uppercase">
            <Monitor className="size-4" aria-hidden />
            Desktop app · Local AI
          </p>
          <h2 className="landing-display text-landing-fg mt-3 text-[clamp(1.6rem,3.6vw,2.4rem)] leading-[1.1] font-bold tracking-[-0.03em]">
            Tangerine, on your desktop.
          </h2>
          <p className="text-landing-fg-muted mt-3 text-base leading-7">
            Ask for the repo you mean in plain English. Search runs on your machine: EmbeddingGemma
            2 embeds your repos and stars on LiteRT, and local RAG finds the nearest match.
          </p>
          <p className="text-landing-fg-muted mt-3 text-base leading-7">
            A small native app with tabs and themes. Sign in with GitHub once and it stays signed
            in. Nothing leaves your computer.
          </p>
          <ul className="text-landing-fg-muted mt-5 space-y-2 text-sm">
            {[
              "Local RAG index over your repos and stars",
              "EmbeddingGemma 2 embeddings on the LiteRT runtime",
              "Semantic search and related repos, even offline",
            ].map((item) => (
              <li key={item} className="flex items-start gap-2">
                <Check className="text-landing-amber mt-0.5 size-4 shrink-0" aria-hidden />
                {item}
              </li>
            ))}
          </ul>
        </div>

        <div className="border-landing-border bg-landing-surface-raised flex flex-col gap-3 rounded-xl border p-4">
          <div>
            <h3 className="text-landing-fg text-sm font-semibold">Download the installer</h3>
            <p className="text-landing-fg-muted mt-1 text-sm">
              A small app that installs, updates and removes Tangerine for you.{" "}
              <a
                href={`${INSTALLER_REPO}#open-it-the-first-time`}
                target="_blank"
                rel="noreferrer"
                className="hover:text-landing-amber underline underline-offset-2"
              >
                Opening it the first time
              </a>
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            {installers.map((installer) => (
              <a
                key={installer.id}
                href={installer.href}
                className="landing-cta-primary landing-cta-compact inline-flex items-center gap-2"
                data-test={`landing-desktop-installer-${installer.id}`}
              >
                <Download className="size-4" aria-hidden />
                {installer.label}
              </a>
            ))}
          </div>
          <h3 className="border-landing-border text-landing-fg mt-2 border-t pt-4 text-sm font-semibold">
            Or run one command
          </h3>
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
            href={AppConfig.links.releases}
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
