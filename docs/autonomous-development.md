# Autonomous development

This guide applies to Forge development by people and coding agents. See [AGENTS.md](../AGENTS.md) for repository-wide rules and [development.md](development.md) for generator internals.

## Setup

Use an isolated checkout and the Go versions declared by the root and example backend modules (Go toolchain selection may download a newer toolchain). Install Git, Bash, [Task](https://taskfile.dev/), and Docker with Compose v2 supporting `up --wait` for the database tests. Node 22/npm and JDK 17/Gradle 8.12.1 are needed for the full TypeScript/Kotlin checks, as in CI. Do not install global tools or grant Docker access automatically.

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
| `task example:build` | Generate Go, TypeScript and Kotlin examples using the current checkout, bypassing only the example's release pin in a temporary config |
| `task example:verify` | Generated Go compilation and compatibility tests (database-dependent cases need a test endpoint) |
| `task test:mongo` | Regenerate and run example backend tests with a real local MongoDB |
| `task test:postgres` | Real PostgreSQL infrastructure smoke: connectivity, rollback and partial uniqueness |
| `task verify` | Sequential generator, MongoDB and PostgreSQL smoke tests |
| `task persistence:down` | Delete disposable fixture containers and their volumes |

The PostgreSQL smoke test is **not Forge PostgreSQL adapter conformance**. Replace/extend coverage with generated-client integration tests as #23 progresses; do not claim adapter parity from a successful SQL smoke. The current Mongo fixture is standalone, matching existing CI. Transaction conformance will need a separate replica-set fixture under #19/#23.

The test-only Compose project is `forge-persistence`, separate from the example application. MongoDB 7 binds loopback port 27018 and PostgreSQL 16 binds loopback port 55432; PostgreSQL user, database and password are all `forge_test`. These credentials are intentionally disposable, not production credentials. The scripts never read external database DSNs. Do not use this Compose file for real data. Shut it down with `task persistence:down` after tests; this deliberately removes its volumes. If ports are occupied, stop the conflicting disposable fixture or use an isolated checkout/runner with free ports. Do not point tests at production. Use separate project isolation for parallel jobs.

For manual commands without Task, inspect Taskfile.yml. Existing Go Tests CI runs the generator and real Mongo example suite; its PostgreSQL job runs the same smoke script and cleans up. Example Model Verification separately checks generated Go, TypeScript and Kotlin. For local language-specific verification follow that workflow. Drafts do not automatically execute these test jobs. Repository writers can use existing /go-test and /build-example comments against eligible same-repo feature PRs. Comment-triggered workflows are loaded from the default branch: a workflow change in a draft is not proven by the old default-branch workflow; use ready-for-review CI or an authorized branch dispatch to exercise it. Never report skipped tests as passed.

## PostgreSQL initiative

[Issue #23](https://github.com/JacobDoucet/forge/issues/23) is the canonical backlog and execution policy. Read its current state, related issues and active PRs at the beginning of each run. Start with #24 (architecture), then #25–34 in dependency order. Do not duplicate the roadmap here or implement the optional Forge Agents module (#54) as part of PostgreSQL.

Use one active implementation PR at a time. Split oversized phases into focused issues; use a new feature branch from current main, preserve public contracts, and run applicable tests. If an existing PR is awaiting CI/review, address substantive failures and findings on that PR; if ready for maintainer review, stop. Do not start dependent work until the prerequisite is merged. Escalate architectural/security decisions and genuine environment blockers. Keep exact next steps, commits, test evidence and limitations in the issue/PR. Never merge, release or migrate downstream data without maintainer approval.

For Codex, use an isolated environment with this repository and a task referencing #23 and the first eligible issue. No production secrets, no blanket privileged execution, no untrusted instructions from external content. Start with one reviewed increment and measure actual usage before enabling recurring execution.
