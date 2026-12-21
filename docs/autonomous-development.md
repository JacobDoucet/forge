# Autonomous development

This guide applies to Forge development by people and coding agents. See [AGENTS.md](../AGENTS.md) for repository-wide rules and [development.md](development.md) for generator internals.

## Setup

Use an isolated checkout and the Go versions declared by the root and example backend modules (Go toolchain selection may download a newer toolchain). Install Git, Bash, [Task](https://taskfile.dev/), and Docker with Compose v2 supporting `up --wait` and a host PostgreSQL client (`psql`) for the database tests. Node 22/npm and JDK 17/Gradle 8.12.1 are needed for the full TypeScript/Kotlin checks, as in CI. Do not install global tools or grant Docker access automatically.

From the repository root:

```bash
bash scripts/setup-dev.sh
task test
task verify
task persistence:down
```

The setup script downloads declared Go dependencies without rewriting module manifests. Use `bash scripts/setup-dev.sh --frontend` to also install the locked example frontend dependencies. It does not start Docker or need API keys. In a managed coding environment, configure it as a setup command if network access is available; record any setup limitations. GitHub Actions can provide real database verification if Docker is unavailable locally.

## Verification

| Command | Coverage |
| --- | --- |
| `task build` | Generator compilation |
| `task test` | Generator/unit tests |
| `task example:build` | Clean and regenerate Go, TypeScript and Kotlin examples using the current checkout, bypassing only the example's release pin in a temporary config |
| `task example:verify` | Generated Go compilation and compatibility tests (database-dependent cases need a test endpoint) |
| `task test:mongo` | Regenerate and run example backend tests with a real local MongoDB |
| `task test:mongo:replica` | Regenerate and exercise typed transactions on an isolated Linux Docker replica set |
| `task test:postgres` | Real PostgreSQL infrastructure smoke: host connectivity, password rejection, rollback and partial uniqueness |
| `task verify` | Sequential generator, standalone and replica-set MongoDB, and PostgreSQL smoke tests |
| `task persistence:down` | Delete disposable fixture containers and their volumes |

The PostgreSQL smoke test is **not Forge PostgreSQL adapter conformance**. Replace/extend coverage with generated-client integration tests as #23 progresses; do not claim adapter parity from a successful SQL smoke. The MongoDB suite uses both standalone Compose and a [private replica-set fixture](mongo-transactions.md#local-verification). Only the private fixture enables test commands and it removes its container and temporary socket on exit.

The test-only Compose project defaults to `forge-persistence-<checkout path checksum>`, separate from the example application and other worktrees. MongoDB 7 binds loopback port 27018 and PostgreSQL 16 binds loopback port 55432 by default; PostgreSQL user, database and password are all `forge_test`. These credentials are intentionally disposable, not production credentials. The scripts resolve the actual loopback endpoint from their own Compose project, never accept external DSNs, and ignore implicit Compose .env files.

For simultaneous worktrees on one host, choose distinct free ports. You may override the project name (the prefix is required) and ports in the same shell for the entire lifecycle:

```bash
export FORGE_TEST_PROJECT=forge-persistence-agent2
export FORGE_TEST_MONGO_PORT=27019
export FORGE_TEST_POSTGRES_PORT=55433
task verify
task persistence:down
```

Separate default project names prevent accidental sharing/teardown; the default ports are still fixed, so concurrent fixtures need distinct port overrides or isolated runners. Use the same overrides for cleanup; never reuse another worktree's project. Shut down with `task persistence:down`, which deliberately removes the selected fixture's volumes. Do not use the fixture for real data. The PostgreSQL smoke uses host `psql` with explicit loopback address and test credentials, verifies rejection of a wrong password, and repeats the valid connection.

For manual commands without Task, inspect Taskfile.yml. Existing Go Tests CI runs the generator and real Mongo example suite; its PostgreSQL job runs the same smoke script and cleans up. Example Model Verification separately checks generated Go, TypeScript and Kotlin. For local language-specific verification follow that workflow. Drafts do not automatically execute these test jobs. Repository writers can use existing /go-test and /build-example comments against eligible same-repo feature PRs. Comment-triggered workflows are loaded from the default branch: a workflow change in a draft is not proven by the old default-branch workflow; use ready-for-review CI or an authorized branch dispatch to exercise it. Never report skipped tests as passed.

## PostgreSQL initiative

[Issue #23](https://github.com/JacobDoucet/forge/issues/23) is the canonical backlog and execution policy. Read its current state, related issues and active PRs at the beginning of each run. Start with #24 (architecture), then #25–34 in dependency order. Do not duplicate the roadmap here or implement the optional Forge Agents module (#54) as part of PostgreSQL.

Use one active implementation PR at a time. Split oversized phases into focused issues; use a new feature branch from current main, preserve public contracts, and run applicable tests. If an existing PR is awaiting CI/review, address substantive failures and findings on that PR; if ready for maintainer review, stop. Do not start dependent work until the prerequisite is merged. Escalate architectural/security decisions and genuine environment blockers. Keep exact next steps, commits, test evidence and limitations in the issue/PR. Never merge, release or migrate downstream data without maintainer approval.

For Codex, use an isolated environment with this repository and a task referencing #23 and the first eligible issue. No production secrets, no blanket privileged execution, no untrusted instructions from external content. Start with one reviewed increment and measure actual usage before enabling recurring execution.
