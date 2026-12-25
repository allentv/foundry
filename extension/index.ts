import type { ExtensionAPI } from "@oh-my-pi/pi-coding-agent";
import { readFileSync, realpathSync, statSync } from "node:fs";
import { basename, dirname, join, resolve, sep } from "node:path";

/**
 * Foundry charter gate
 *
 * Blocks write-capable tool calls whose target falls under a path listed in
 * the charter's `## Protected paths` section (path given by the
 * FOUNDRY_CHARTER env var; the workflows set it).
 *
 * Fail directions (the contract):
 *   - FOUNDRY_CHARTER unset  -> inert (nothing configured, nothing enforced).
 *   - set but unreadable, unparsable, or missing `## Protected paths`
 *     -> EVERY write is blocked (fail-closed on misconfiguration).
 *   - section present but empty -> writes allowed (explicitly unprotected).
 * The charter is re-read when its mtime changes, so tuning it mid-session
 * applies on the next call.
 *
 * Scope: `write`/`edit`/`apply_patch`/`ast_edit` payload shapes. Bash writes
 * are NOT chartered — the dispatcher reruns the deterministic gates outside
 * the session (`foundry dispatch gate`), which is the backstop.
 */
export default function foundryCharterGate(pi: ExtensionAPI) {
  const charterFile = process.env.FOUNDRY_CHARTER;
  if (!charterFile) return;

  const WRITE_TOOLS: Record<string, true> = {
    write: true,
    edit: true,
    apply_patch: true,
    ast_edit: true,
  };

  interface CharterState {
    mtimeMs: number;
    protectedPaths: string[];
  }
  let cached: CharterState | null = null;
  let broken: string | null = null;

  // Re-resolve the charter on mtime change; on any read/parse failure record
  // why and let the handler fail closed.
  function reload(): void {
    try {
      const st = statSync(charterFile!);
      if (cached && cached.mtimeMs === st.mtimeMs) return;
      const lines = readFileSync(charterFile!, "utf8").split("\n");
      const start = lines.findIndex((l) => l.trim() === "## Protected paths");
      if (start === -1) throw new Error("no '## Protected paths' section");
      const paths: string[] = [];
      for (let i = start + 1; i < lines.length; i++) {
        if (/^##\s/.test(lines[i])) break;
        const bullet = lines[i].match(/^\s*-\s+(.+)$/);
        if (bullet) paths.push(bullet[1].trim().replace(/^`|`$/g, ""));
      }
      cached = { mtimeMs: st.mtimeMs, protectedPaths: paths };
      broken = null;
    } catch (err) {
      cached = null;
      broken = err instanceof Error ? err.message : String(err);
    }
  }

  // Resolve through symlinks, including not-yet-existing targets: realpath
  // the nearest existing ancestor and re-append the missing tail.
  function realPath(p: string): string {
    let current = resolve(p);
    const tail: string[] = [];
    for (let i = 0; i < 64; i++) {
      try {
        const real = realpathSync.native(current);
        return tail.length === 0 ? real : join(real, ...tail.slice().reverse());
      } catch {
        const parent = dirname(current);
        if (parent === current) return resolve(p);
        tail.push(basename(current));
        current = parent;
      }
    }
    return resolve(p);
  }

  // Every filesystem target a write-capable call can touch: direct path
  // fields plus the payload headers of the edit/apply_patch formats.
  function targetsOf(input: Record<string, unknown>): string[] {
    const out: string[] = [];
    for (const key of ["path", "file", "filePath", "dst", "rename"]) {
      const v = input[key];
      if (typeof v === "string" && v.trim()) out.push(v.trim());
    }
    const payload = input.input;
    if (typeof payload === "string") {
      const open = payload.match(/^@@:open[ \t]+(\S+)/m);
      if (open) out.push(open[1]);
      for (const m of payload.matchAll(/^\[([^\]#\n]+)#/gm)) out.push(m[1].trim());
      for (const m of payload.matchAll(/^\*\*\* (?:Add|Update|Delete) File: (.+)$/gm)) out.push(m[1].trim());
      for (const m of payload.matchAll(/^\*\*\* Move to: (.+)$/gm)) out.push(m[1].trim());
      for (const m of payload.matchAll(/^MV[ \t]+(\S+)/gm)) out.push(m[1]);
      for (const m of payload.matchAll(/^REM[ \t]+(\S+)/gm)) out.push(m[1]);
    }
    return out;
  }

  // No session-kind guard: task subagents run headless in their own fresh
  // closures, and the env var is set for them too — the charter binds every
  // session this process starts.
  pi.on("tool_call", async (event, ctx) => {
    if (!WRITE_TOOLS[event.toolName]) return;

    reload();
    if (broken || !cached) {
      return {
        block: true,
        reason: `FOUNDRY: charter unusable (${broken ?? "no state"}) — every write is blocked until ${charterFile} is fixed.`,
      };
    }

    const input = (event.input ?? {}) as Record<string, unknown>;
    const protectedReal = cached.protectedPaths.map((p) => realPath(resolve(ctx.cwd, p)));

    for (const raw of targetsOf(input)) {
      let target = raw;
      // Scheme parsed as plain text on purpose: a `x://` regex literal
      // breaks omp's dependency rewriter at load time.
      const schemeAt = target.indexOf("://");
      if (schemeAt > 0 && /[a-z]/i.test(target[0])) {
        const proto = target.slice(0, schemeAt).toLowerCase();
        if (proto === "local") continue; // session-scoped artifact store
        if (proto === "file") {
          target = target.slice(schemeAt + 3);
        } else {
          return {
            block: true,
            reason: `FOUNDRY: ${raw} is a non-file target (${proto}://) — cannot check it against the charter; blocked.`,
          };
        }
      } else if (!target.startsWith("/") && /^\S+:\S+$/.test(target) && target.split(":")[0].includes(".")) {
        target = target.split(":")[0]; // archive/db selector: gate the container file
      }
      const abs = realPath(resolve(ctx.cwd, target));
      const hit = protectedReal.find((p) => abs === p || abs.startsWith(p + sep));
      if (hit) {
        return {
          block: true,
          reason: `FOUNDRY: ${abs} is under a protected path (${hit}) — the charter forbids factory writes there.`,
        };
      }
    }
  });
}
