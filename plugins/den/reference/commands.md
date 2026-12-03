# Commands

den has nine commands. Every command takes `--den-home <dir>` (or `$DEN_HOME`) to use another den
home (the folder that holds den's config and state) than `~/.den`.

| Command | What it does |
|---|---|
| [`den up <nest>`](#den-up) | create the nest's instance if needed, then run Claude in it, with a first prompt if you give one |
| [`den exec <nest> -- <cmd>`](#den-exec) | create the instance if needed, run one command, return its exit code |
| [`den task <nest> -- "<prompt>"`](#den-task) | run Claude on one prompt without a terminal, create the instance if needed and remove it after if den created it |
| [`den shell [<instance>]`](#den-shell) | open a `bash -l` shell in an existing instance |
| [`den ls`](#den-ls) | list the instances den created |
| [`den rm <instance>`](#den-rm) | remove an instance: its VM, the worktrees den made, its files |
| [`den build <template>`](#den-build) | build a template, see [templates.md](templates.md) |
| [`den scan [folder]`](#den-scan) | find the git clones under a folder and record where each origin is cloned |
| [`den version`](#den-version) | print den's version |

A **nest** is what you declare in a `den.yaml` ([den-yaml.md](den-yaml.md)). An **instance** is the
sbx sandbox, a microVM, that den creates from it. The instance is named `<nest>`, or
`<nest>.<branch>` with `-w`. That name is also the sbx sandbox name, so `sbx` commands accept it too.

**Shell completion.** `den completion <bash|zsh|fish|powershell>` prints the completion script of
your shell, and `den completion <shell> --help` says how to load it. With it, `den rm <TAB>` and
`den shell <TAB>` offer the instances `den ls` lists, and `den up <TAB>` and `den exec <TAB>` offer
the nests den can see from the current folder. A template, a `--workdir` and the command after
`den exec … --` offer no file name: none of them is a host path.

## `den up`

```bash
den up <nest> [-w <branch>] [--only a,b | --without a,b | -i] [--repo <path>]... [--workdir <vm path>] [--detach] [-- <prompt>]
```

Creates the instance if it does not exist, then attaches Claude to it, in the nest's
[start folder](den-yaml.md#start-folder). When you quit Claude, run the same `den up` command again
to attach again (with the same `-w <branch>` for a worktree instance, and without the first prompt). With
`add_dirs: true`, Claude also gets the other mounted repos with `--add-dir`, see
[den-yaml.md](den-yaml.md#other-repos-in-claudes-context).

| Flag | Effect |
|---|---|
| `-w, --worktree <branch>` | run on a git worktree of every repo, on that branch, see [Worktrees](#worktrees) |
| `--only a,b` | mount only these optional repos |
| `--without a,b` | do not mount these optional repos |
| `-i, --interactive` | pick the optional repos from a checklist (needs a terminal) |
| `--repo <path>` | also mount this folder (repeatable); the VM keeps it for its whole life |
| `--workdir <vm path>` | start Claude in this folder, this time only |
| `--detach` | create or start the instance, leave it running, and do not attach |

Optional repos are described in [den-yaml.md](den-yaml.md#optional-repos).

**A first prompt.** Write it after `--`, as one quoted argument:

```bash
den up api -w fix-login -- "Fix the login test, then run the suite"
```

Claude opens as usual and submits the prompt at once. den passes it as your shell gives it, several
lines, quotes and a leading `-` included. Inside double quotes your shell expands `$` and runs, on the
host, what is between backticks: use single quotes for those. The prompt is for this attach only: den
does not keep it. Run `den up` without it to attach again, or Claude gets it a second time. On an
instance that already runs, it opens a new Claude session. If Claude shows a first-run question, the
prompt does not run while that question is open. den refuses an empty prompt, a prompt of one plain
word (Claude would run `update` or `mcp` as its own command; `/review` passes), more than one argument
after `--`, and a prompt with `--detach`, which starts no Claude session.

Without a nest name, `den up` fails and lists the nests it can see.

**Before it changes anything**, den checks what it can: an unknown nest, a missing repo, a template
that is not built, no template named anywhere, a missing local [kit](den-yaml.md#every-key) or
[layer](security.md#layers), `-i` without a terminal, an sbx older than v0.54.0. A refusal names the
file or the command that fixes it. A [repo key without a folder](den-yaml.md#repos) is the exception:
in a terminal, den lists the keys and asks before it starts the instance without them.

**After it creates the VM**, den prints two kinds of alerts on stderr. They do not stop `den up`:

- `warning: the global sbx rule <id> opens <host> to every VM` for each rule of the global sbx
  policy that sbx did not create, and `allows every host` for a rule that allows every host (as
  the `allow-all` preset does). See [security.md](security.md#what-the-vm-can-reach).
- `note: the SSH agent at <socket> holds no key`, `note: no SSH agent answers at <socket>` or
  `note: SSH_AUTH_SOCK is not set`, when sbx forwards the SSH agent to the VM and the VM may not
  be able to use it. See [ssh.md](ssh.md#check).

den prints them only when it creates the VM, never when it attaches to an existing one. den waits
at most 3 seconds for these checks in total; a check that fails or does not finish in time prints
nothing.

**On an instance that already exists**, den attaches and changes nothing. If the nest's config
changed since the instance was created, den warns and tells you to run `den rm <instance>` then
`den up` again. `--only`, `--without`, `-i` and `--repo` on an existing instance are ignored with a
warning for the same reason.

**A VM den did not create.** If an sbx sandbox with the instance's name exists but den has no record
of it, den refuses and names `sbx rm <name>`. den never adopts a VM it did not create.

`sbx stop <instance>` stops a VM without removing it; `den up` starts it again.

## `den exec`

```bash
den exec <nest> [-w <branch>] [--only a,b | --without a,b] [--repo <path>]... [--workdir <vm path>] -- <cmd> [args...]
```

Creates the instance like `den up` if needed, then runs one command in the start folder and returns
its exit code. The `--` is required. `den exec` never asks a question (`-i` is refused). It writes
its own messages to stderr, so stdout carries only the command's output. No terminal is allocated.
Unverified: whether your stdin reaches the command.

```bash
den exec demo -- git status
den exec demo -w feature/123 -- bash -lc 'npm test'
den exec demo -- cat package.json > package.copy.json
```

- `den exec demo -- cat package.json > package.copy.json` writes a file that holds only the command's output.

When den itself fails (a refusal, an sbx error), the exit code is 1, the same as a command that
exits 1: read stderr to tell them apart.

## `den task`

```bash
den task <nest> [-w <branch>] [--only a,b | --without a,b] [--repo <path>]... [--workdir <vm path>] [--json] -- "<prompt>"
```

Runs Claude headless (`claude --dangerously-skip-permissions -p`) in the nest's VM on one prompt, with
no terminal, and returns Claude's exit code. The `--` and the prompt are required, and the prompt
follows the rules of [`den up`'s first prompt](#den-up): one argument, a one-word prompt that
Claude could read as a command is refused, never recorded. `den task` never asks a question (`-i` is
refused: use `--only` or `--without`). It writes its own messages to stderr, so stdout carries only
Claude's output. The kit's settings apply as they do to `den up`, and `add_dirs` works the same.

```bash
den task demo -- "Run the tests and say which ones fail"
den task demo -w feature/123 --json -- "Summarize the diff" > result.json
```

What den does at the end depends on the instance it found, whatever Claude's exit status:

| Found | den does |
|---|---|
| no record and no VM | creates the instance, runs Claude, then removes it like `den rm` without `--force` |
| a record and a VM (running or stopped: `sbx exec` starts a stopped VM, measured) | runs Claude and leaves the instance |
| a record without a VM | recreates the VM, runs Claude and keeps it: the record was there before the call |

A VM without a record is refused before anything runs, as in `den up`.

Before removing an instance it created, den asks the VM for any other Claude (`pgrep -c -x claude`,
which matches a Claude started by `sbx exec` and an attached one alike, measured): a second session
attached meanwhile must not lose its VM. Only exit status 1 with the count `0` on stdout removes, so an
sbx failure that itself exits 1 keeps the instance rather than passing for "no Claude". The removal never forces, so a worktree with
changes keeps everything. In every other case den keeps the instance and says why on stderr, and
Claude's exit status stays the exit status:

- ``warning: kept <instance>: another Claude runs in it — run `den rm <instance>` when it ends``
- `` warning: kept <instance>: cannot tell whether another Claude runs in it (<error>) — run `den rm <instance>` ``
- `warning: kept <instance>: <reason of the refused removal>`, which names the files and the remedy.

A race remains: a Claude started between the check and the removal is not seen.

Unless `sessions: false`, each run leaves its transcript in `sessions/<instance>/` under the den home, which
`den rm` keeps, so a later run on the nest prints `<instance> loads the sessions kept in <dir>` on stderr.

**`--json`** adds `--output-format json`, so the caller can tell a result of Claude from a failure of
den or sbx. Claude prints one object; measured on 2026-12-03 with Claude Code 2.1.325, its keys include
`type` (`"result"`), `subtype` (`"success"`), `is_error`, `result` (the reply text), `session_id`,
`num_turns`, `duration_ms`, `total_cost_usd`, `usage`, `stop_reason` and `permission_denials`.

**stdin.** den forwards its stdin to Claude. With an open stdin that sends nothing (a pipe left open),
Claude waits 3 seconds, prints `Warning: no stdin data received in 3s, proceeding without it. …` on
stderr, then runs; redirect `</dev/null` to skip the wait.

**Exit status.** 0 when Claude exits 0; Claude's own status when it is above 0 (an invalid `--model`
gives 1, with the messages on stderr, measured); 1 when den fails (a refusal, an sbx error), the same as
a Claude that exits 1, so read stderr to tell them apart without `--json`; 125 when sbx cannot execute
(a missing sandbox, measured).

**Ctrl-C and SIGTERM.** A Claude in the VM survives the end of the local `sbx exec` (measured), so den
kills the Claude of this call in the VM, by the session id it drew for the call (`pkill -f <session id>`,
on an existing instance too; Claude and its child processes end within about a second, measured),
waits up to 5 seconds for it to end when it created the instance (`pgrep -c -f <session id>` until it
answers 1 with the count `0`, as in the check above; no wrapper process matches its own pattern,
measured), then applies the rules above. If it
did not stop, the instance stays:
`` warning: kept <instance>: its Claude did not stop — run `den rm <instance>` ``; if the check itself
fails (the VM gone, sbx failing), it stays with
`` warning: kept <instance>: cannot tell whether its Claude stopped (<error>) — run `den rm <instance>` ``.
Cleanup is bounded to
2 minutes. den then exits 1 with the interrupted `sbx exec` error on stderr, the prompt hidden
(`den: sbx --no-input exec … --session-id <uuid> -- <prompt>: interrupted (canceled): signal: killed`),
also when sbx exits on its own with a status of its own (130, say) before den kills it: that status
answers the signal, so den never returns it as Claude's.
A `SIGKILL` of den runs no cleanup and leaves the VM. An `sbx exec` that ends with no exit status while den
runs (killed by a signal, or a closed stdout under `| head`) gets the same kill and wait, since its Claude
can survive it too; den then exits 1 with that error.

**Known limits, not handled.**

- A `den task` that fails or is interrupted while it creates the instance leaves its record, and perhaps
  a VM. The next `den task` finds it Recorded or Live and keeps it: remove it with `den rm <instance>`.
- Two `den task` runs on the same nest at once, without `-w`, can both create the same instance.
- Code Mode is off: under `-p` Claude Code turns it on only when `CLAUDE_CODE_EXPERIMENTAL_CODE_MODE`
  is in the `env` block of `--settings` (read in the 2.1.334 binary, not run), and den passes no
  `--settings`. On 2.1.325 that setting changed nothing observed.

**Unverified.** What this section calls measured was measured on 2026-12-03 with Claude Code 2.1.325 in
the VM; these points were not:

- Whether an sbx failure exits 1 on its own (none found, none excluded). The removal check above does
  not rely on the status alone, so such a failure keeps the instance.
- How a terminal stdin behaves through `sbx exec` (it has no `-t`, so Claude likely sees a pipe and
  takes the 3-second path above).
- Code Mode on 2.1.334.

## `den shell`

```bash
den shell [<instance>] [--workdir <vm path>]
```

Opens `bash -l` in an instance that already exists; it never creates one. Without a name, den picks
the instance whose repos contain the current directory, then the only running instance; otherwise
it lists the candidates and asks you to name one.

`claude` typed in this shell runs without `--dangerously-skip-permissions`, unlike the Claude that
`den up` attaches. See [den-yaml.md](den-yaml.md#profiles).

## `den ls`

Lists the instances den recorded and the state of their VM:

```
INSTANCE  NEST  BRANCH   STATUS   PROJECT
demo      demo           running  /path/to/project
```

- `STATUS` is sbx's state of the VM (`running`, `stopped`), or `missing` when the record exists but
  the VM is gone; the same `den up` command creates it again.
- `PROJECT` is the project folder of a nest from a project `den.yaml`; it is empty for a nest of the
  global file.

An unreadable record is reported on stderr, never hidden. `den ls` does not list sbx sandboxes that
den did not create: `sbx ls` lists them all.

## `den rm`

```bash
den rm <instance> [--force]
```

Removes an instance den created, in this order: its VM, the worktrees den made, the folders den
generated for it (its run dir and generated kits, see [files.md](files.md)), then its record (the
file in which den notes what it created). It acts only on an instance den has a record of. It
removes only the worktrees den created; a repo or worktree den found in place is never touched.
Claude's sessions stay in `<den home>/sessions/<instance>/`: `den rm` prints that path when the
folder holds something or is a link you put in its place, and removes the folder when it is empty
(see [den-yaml.md](den-yaml.md#sessions)).

**Why `den rm` refuses.** There is no trash, so `den rm` refuses, before it removes anything (the VM
included):

| Refusal | What to do |
|---|---|
| a worktree den created holds modified or untracked files, or ignored files (an ignored folder such as `node_modules/` does not count: it is deleted) | commit or copy them, or `--force` to discard them |
| a worktree holds commits that no branch, remote branch or tag contains (a detached HEAD: git is on a commit, not a branch) | `git branch <name>` in the worktree, or `--force` to discard them |
| another instance mounts the same worktree (two nests that share a repo and a `-w` branch) | remove the other instance first |
| a worktree is locked by something other than den | unlock it with `git worktree unlock`; `--force` does not override this |
| the instance's record is unreadable, or another record is unreadable while this instance has worktrees den created | fix or delete the file it names |
| the record names a run dir or a generated folder that is not where den places it | fix or delete the record it names |
| no record of the instance | `den ls` lists what den knows; `sbx rm <name>` removes a VM den did not create |

The refusal names the files or commits concerned (the first five, then a count). `--force` discards
modified, untracked and ignored files and unreachable commits.

## `den build`

```bash
den build <template> [--pull] [--yes] [--force]
```

Builds a template declared in a `den.yaml`. See [templates.md](templates.md#den-build).

## `den scan`

```bash
den scan [folder] [--yes]
```

Finds the git clones under `folder` (the current directory by default) and records, in
`~/.den/state/v2/repos.yaml`, the folder of each origin. `den up` reads that table for the
[repo keys](den-yaml.md#repos) that a `den.yaml` declares with an `origin` and no folder. `den scan`
never rewrites a `den.yaml`.

**What it walks.** Up to 20 levels down, without following symlinks. It skips the den home,
`~/Library`, `node_modules`, `vendor` and folders that start with a dot, and does not descend into a
clone, nor into a worktree or submodule (a folder whose `.git` is a file or a link). It reads each clone's `.git/config` itself, and every remote counts: a clone is known by the
identity of each of its remotes ([identity](den-yaml.md#repos) ignores scheme, user, port and `.git`).
It runs no process. A folder inside the den home is refused: it holds den's own files, not your clones.
A path that holds a control or format character (such as a bidi override) is skipped, and so is a `.git/config` that is not a regular
file or is over 1 MiB. Run from a clone, or from inside one, `den scan` names the parent folder to
scan instead.

**What it prints**, in this order:

- `replace <identity>: <old> → <new>`: the table held another folder for that identity, and it is
  gone or no longer holds it;
- `duplicate <identity>: using <path>, not <others>`: several clones carry it; den keeps the table's
  folder when it still holds the identity, else picks the clone whose `origin` remote has the
  identity, else the first path;
- `add <identity> → <path>` for each origin that a `den.yaml` you can see declares, then
  `and <n> other clones`;
- `stale <identity>: <path> no longer holds it`: reported and kept, never deleted;
- after the write, `still missing: <key> (<file>): git clone <origin>` for each declared origin with
  no folder yet.

**Confirmation.**

| Run | Additions | Replacements |
|---|---|---|
| in a terminal | one question for everything | one question for everything |
| in a terminal, `--yes` | written without a question | still asks |
| no terminal, `--yes` | written | listed as `not written (needs a terminal)` |
| no terminal, no `--yes` | refused | refused |

A replacement moves the folder an existing nest mounts, so `--yes` does not cover it. `--yes` writes
the additions without listing each one: only those a `den.yaml` declares are named. When several
clones carry one identity, the choice follows the `duplicate` rule above, so check the `duplicate`
lines before you run a first scan with `--yes`.

An SSH alias (`Host gitlab-perso`) or git's `insteadOf` gives a remote another identity than the
URL in the `den.yaml`: `den scan` does not find that clone. Put the key in your global `den.yaml`
with a `path` and the real `origin` instead ([den-yaml.md](den-yaml.md#repos)).

## `den version`

Prints the version stamped at build time. `den --version` and `den -v` print the same line.
`task build` stamps the `git describe` of the checkout. A plain `go build` answers `den dev`.

## Worktrees

`-w <branch>` runs the instance on a git worktree of every repo, on that branch. When the branch does
not exist, den creates it from `origin/HEAD`, or from the current HEAD when there is no
`origin/HEAD`, without tracking. git keeps the branch name as you typed it. Each worktree is mounted
in the VM at the repo's usual path, so paths in the VM do not change.

```bash
den up demo -w feature/123
den up demo
```

- `den up demo -w feature/123` runs the instance `demo.feature-123`.
- `den up demo` runs the instance `demo`, on the repos as they are.

The two instances run side by side. A second `den up demo -w feature/123` attaches to the same
instance. In the instance name, every character other than a letter, a digit or `-` becomes `-`. Two
branches that give the same name (`feat/x` and `feat.x`) are refused for the second one.

Where the worktrees live is set by `worktrees:` in the global file (`~/.den/den.yaml`), or per nest:

| `layout` | Worktree of the repo at `<repo path>` on branch `<branch>` |
|---|---|
| `central` (default) | `<root>/<branch>/<repo folder name>`, with `root` default `~/.den/wt` |
| `per-repo` | `<repo path>/.den/<branch>` |

`<branch>` here is the flattened branch (`feature-123`).

- Every repo of the instance, `--repo` folders included, must be the **root of a git repository**.
  A folder inside a repository, or a folder that is not in one, is refused with `-w`: drop `-w`, or
  fix the repo path.
- A worktree that already exists at that path on another branch is refused.
- den locks each worktree it creates (`git worktree lock`). A worktree that already exists at that
  path on the right branch is used as found and left unlocked; `den rm` never removes it.
- The VM sees the repo's git directory at `/den-git/<repo folder name>`, read-write, so it can
  commit. The worktree's `.git` file is read-only. See
  [security.md](security.md#what-the-vm-can-write).
- `den rm demo.feature-123` removes the worktrees den made, after the checks in
  [`den rm`](#den-rm). The branch stays.
