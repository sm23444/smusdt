import { spawnSync } from "node:child_process";
import { cpSync, existsSync, mkdirSync, rmSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const projectRoot = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const frontendRoot = resolve(projectRoot, "web");
const frontendOutput = resolve(frontendRoot, "dist");
const embeddedAssets = resolve(projectRoot, "static", "secure");
const isWindows = process.platform === "win32";
const requiredPnpmVersion = "10.28.2";
const pnpmEnv = { ...process.env, CI: "true", HUSKY: "0" };

function runPnpm(args, captureOutput = false) {
  const command = isWindows ? process.env.ComSpec ?? "cmd.exe" : "pnpm";
  const commandArgs = isWindows
    ? ["/d", "/s", "/c", `pnpm ${args.join(" ")}`]
    : args;

  return spawnSync(command, commandArgs, {
    cwd: frontendRoot,
    env: pnpmEnv,
    encoding: captureOutput ? "utf8" : undefined,
    stdio: captureOutput ? ["ignore", "pipe", "inherit"] : "inherit",
  });
}

const versionResult = runPnpm(["--version"], true);
if (versionResult.error) {
  throw versionResult.error;
}

const pnpmVersion = versionResult.stdout.trim();
if (versionResult.status !== 0) {
  process.exit(versionResult.status ?? 1);
}
if (pnpmVersion !== requiredPnpmVersion) {
  throw new Error(
    `Release builds require pnpm ${requiredPnpmVersion}; found ${pnpmVersion || "an unknown version"}.`,
  );
}

for (const args of [
  ["install", "--frozen-lockfile", "--shamefully-hoist"],
  ["run", "build:prod"],
]) {
  const result = runPnpm(args);
  if (result.error) {
    throw result.error;
  }
  if (result.status !== 0) {
    process.exit(result.status ?? 1);
  }
}

if (!existsSync(resolve(frontendOutput, "secure.html"))) {
  throw new Error(`Frontend build output is missing secure.html at ${frontendOutput}`);
}

rmSync(embeddedAssets, { recursive: true, force: true });
mkdirSync(embeddedAssets, { recursive: true });
cpSync(frontendOutput, embeddedAssets, { recursive: true });
