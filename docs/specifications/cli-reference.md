# CLI Reference

## Binary name

`vorbere`

## Global flags

- `--config <path|url>`: path or `http(s)` URL to task config file (default: `vorbere.yaml`)

Behavior:

- When `--config` is a remote URL, `repositories[].headers` environment variable expansion is disabled.
- Config loading applies `vars` template expansion (`${{ .vars.NAME }}`) to supported fields in tasks and repositories.
- Undefined `vars` references are treated as configuration/load errors (exit code `2`).

## Commands

### `vorbere init`

Create `vorbere.yaml` template.

Behavior:

- Fails if target files already exist.
- Creates only `vorbere.yaml` (single-file manifest).
- Includes placeholder tasks and a commented repository example. Sync has no active file rules until you configure a repository.

### `vorbere tasks list`

List task names from `vorbere.yaml`.

### `vorbere run <task> [--dry-run] [-- args...]`

Run one task from `vorbere.yaml`.

Behavior:

- Executes task commands via `bash -lc`.
- Resolves and runs `depends_on` first.
- An undefined requested task exits with code `4`. The error names the task, suggests a correction when there is exactly one close match, and points to `vorbere tasks list`.
- `--dry-run` prints command-bearing task names in dependency order without starting any commands. Shared dependencies appear once, and task groups without a command are omitted.
- The plan omits command text, environment values, and task arguments. Arguments after `--` are treated as task arguments, so put `--dry-run` before `--`.
- A dry run resolves only the requested task and its dependencies. Errors in that graph prevent the plan from being printed. The manifest is still loaded using the usual `--config` rules.

### `vorbere validate`

Check the manifest and report the first configuration error with exit code `2`.
A successful check prints `Manifest is valid.`

- Checks a single YAML document, manifest fields, references to top-level `vars`, and task dependencies.
- Checks sync rule configuration, HTTP(S) source URL syntax, applicable octal file permissions, and digest syntax and length.
- Detects identical destination paths for raw and zstd outputs after lexical path normalization. Archive contents, filesystem aliases, and case-insensitive path equivalence are outside this check.
- Reads or fetches the configuration selected by `--config` using the normal header expansion rules. Missing shell environment variables in `out_dir` still expand to empty strings. Validation does not execute commands, fetch sync artifacts, verify downloaded bytes, or write output files.

### `vorbere lock`

Fetch the artifacts in a local manifest and write `vorbere.lock` beside that manifest. The command verifies configured download digests before saving the lock. It does not extract artifacts or write sync outputs. Re-run it to accept intentional changes to the configured sources or their contents. If a fetch or digest check fails, the previous lock is kept.

To enforce the lock, run `vorbere sync --locked`. See the [artifact lock format](manifest-reference.md#artifact-lock) for what it pins.

### `vorbere sync`

Sync files from `repositories` in `vorbere.yaml`.

Default behavior:

- backup strategy: `timestamp`
- prints per-file progress lines: `[index/total] outcome path`
- prints result summary: `created`, `updated`, `unchanged`
- digest behavior (`download_digest` / `output_digest`) follows the manifest specification in `docs/specifications/manifest-reference.md`

Flags:

- `--overwrite`: overwrite existing files without creating timestamp backups
- `--dry-run`: print planned changes without writing files. Planned changes alone do not affect the exit code.
- `--check`: print the same plan and exit with code `7` if sync would create or update any output. Use it in CI to detect differences.

- `--locked` requires a valid `vorbere.lock` beside the local manifest and verifies each artifact against it before applying that rule. It also works with `--dry-run` and `--check`. If an artifact fails verification, earlier outputs may already have been applied. Lock read and verification failures exit with code `6`. HTTP(S) configuration URLs are unsupported by `lock` and `sync --locked`.

- `--cache` requires `--locked` and reuses previously verified artifacts. A missing or corrupt entry is downloaded and, after verification, saved during normal sync.
- `--offline` requires `--locked` and uses only cached artifacts. It implies `--cache` and exits with code `6` if a required artifact is unavailable or corrupt.

Cache entries contain downloaded bytes and are named by their locked SHA-256 under `vorbere/artifacts` in the platform's user cache directory. Both cache modes verify the locked SHA-256 and any configured download digest before using the bytes. On Unix, the cache accepts only private directories and regular files. On Windows it relies on the user cache directory's access controls. The cache can contain private artifacts and persists until removed.

Run `vorbere lock` when setting up the lock file, then run `vorbere sync --locked --cache` while online to populate the cache, then `vorbere sync --locked --offline` to reuse it without network access.

The read-only modes verify configured digests and never populate or repair the cache. Unless offline, they download artifacts when no cache hit is available. Missing files, changed contents, and permission changes that sync would apply count as differences. Unmanaged files are outside the check. Configuration and sync failures retain their usual exit codes even if earlier outputs differed. When combined with `--dry-run`, `--check` still reports differences through its exit code. `--overwrite` has no effect in either read-only mode.

### `vorbere completion [bash|zsh|fish|powershell]`

Generate shell completion scripts.

Behavior:

- Prints the completion script to stdout.
- Supports shell-specific subcommands: `bash`, `zsh`, `fish`, `powershell`.
- For shell-specific setup instructions, run `vorbere completion <shell> --help`.

Examples:

- Load bash completion in current session: `source <(vorbere completion bash)`
- Write zsh completion file: `vorbere completion zsh > "${fpath[1]}/_vorbere"`

## Exit codes

- `0`: success
- `2`: configuration/load error
- `4`: undefined task
- `5`: task execution failed
- `6`: sync execution failed
- `7`: `sync --check` found outputs that would change
- `1`: other unclassified errors
