/* Keyboard shortcuts for tabs and navigation (Crafted's set). Ctrl/Cmd+B is
   handled by the shared SidebarProvider; registering it here would toggle twice. */
import { useHotkeys } from "@tanstack/react-hotkeys";
import type { ShellCommands } from "./use-shell-commands";

export function useShellShortcuts({ commands }: { commands: ShellCommands }) {
  useHotkeys(
    [
      { hotkey: "Mod+W", callback: commands.closeActive },
      { hotkey: "Control+F4", callback: commands.closeActive },
      { hotkey: "Mod+Shift+T", callback: commands.reopenClosed },
      { hotkey: "Control+Tab", callback: commands.nextTab },
      { hotkey: "Control+PageDown", callback: commands.nextTab },
      { hotkey: "Control+Shift+Tab", callback: commands.previousTab },
      { hotkey: "Control+PageUp", callback: commands.previousTab },
      { hotkey: "Alt+ArrowLeft", callback: commands.back },
      { hotkey: "Alt+ArrowRight", callback: commands.forward },
      { hotkey: "Mod+R", callback: commands.reload },
      { hotkey: "Mod+Q", callback: commands.quit },
      { hotkey: "Mod+,", callback: () => commands.open({ path: "/settings" }) },
    ],
    // Radix controls preventDefault keys they handle; shortcuts should still fire.
    { ignoreDefaultPrevented: true },
  );
}
