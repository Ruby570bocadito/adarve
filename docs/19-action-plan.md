# 19 · Action plan (December 2026)

> Follows from [18 · Project review](18-review-2026-12.md). Defect IDs
> (D1…D10) refer to section 5 of that review. Sizes: **S** ≤ 1 day,
> **M** 2-5 days, **L** 1-2 weeks, **XL** more than that.

## Strategy

**Console first, built to grow into the fleet; catalog depth as a parallel
track.**

- **Track A — Cockpit:** turn `adarve ui` from a poster into the place
  where you operate the machine: drill-down, search, live scans, and the
  actions (exceptions, harden, rollback, surface fix) with the same safety
  as the terminal. This is what fixes "I don't like the dashboard or how
  it's operated".
- **Track C — Depth:** grow the catalog, map frameworks, build the
  golden lab. This is what makes the tool defensible for an auditor and
  unblocks v1.0.
- **Track B — Fleet:** agent + server, *reusing* the new console. Starts
  after A's foundation is in place, so the fleet console is not a second
  frontend written from scratch.

```text
 Phase 0   Phase 1 (A)                 Phase 3      Phase 4 (B)
 safety ─▶ cockpit foundation ─▶ actions ─▶ v1.0 ─▶ fleet
           └──────── Phase 2 (C): depth, in parallel ────────┘
```

## Decisions to make first

| ID | Decision | Options | Recommendation |
|---|---|---|---|
| **DEC-1** | Direction | A cockpit · B fleet now · C depth only | **A, then B; C in parallel.** |
| **DEC-2** | Can the local console change the system? (ADR-0008 point 5) | Keep read-only · allow actions with step-up confirmation | **Allow**, through a new ADR-0012 that supersedes point 5 (design in Phase 1b). |
| **DEC-3** | Frontend stack for the new console | Hand-written vanilla (ADR-0008 point 6) · Preact/React + TypeScript + Vite, built to static files and embedded with `go:embed` | **Preact + TS + Vite.** The fleet console is planned in React; building the cockpit in the same stack means B reuses it. Lockfile pinned, `npm ci` in CI, output embedded, CSP unchanged (static bundle, no CDN). |
| **DEC-4** | CIS licensing ([14](14-marcos-y-licencias.md)) | Map CIS IDs only (no text) · skip CIS, map STIG/ENS | Map **IDs and benchmark versions only**, no benchmark text. Confirm against the CIS terms before publishing. |

---

## Phase 0 — Safety and honesty fixes

One PR, no design decisions needed. **Size: M.** **Status: done** on branch `fix/phase0-safety` (see the notes column).

| # | Task | Defect | Size | Done when |
|---|---|---|---|---|
| 0.1 | `surface fix` arms the dead-man through `armDeadman` (system task first, warning on fallback). Extract the helper so both commands share it. | D1 | S | ✅ `withDeadman` in `internal/cli/deadman.go`, used by both; `TestWithDeadmanWiresAllHooks`. Still to do by hand: reboot a Windows VM mid-confirmation after `surface fix --include-remote --apply`. |
| 0.2 | `plan.go:363`: stop ignoring the failed `saveMerged`. Downgraded after review (rollback never depended on it, and the next step's write-ahead save already refuses to apply): logged to `changes.log` instead of stopping the run. Existing `TestSaveFailureRevertsAppliedSteps` covers the store failing. | D3 | S | ✅ |
| 0.3 | `rollbackFiltered` returns its error; items whose remote entries are still pending become `failed` with the change ID instead of `reverted`; the event carries the error and the CLI prints it in red. Also dropped the unconditional "(revertido)" suffix on failed items. | D4 | S | ✅ `TestRemoteRevertFailureIsReported`, `TestRemoteRevertSuccessHasNoError`. |
| 0.4 | Console: never map API errors to `[]`. Each view gets an error state with a retry button; persistent banner replaces 5 s toasts for failures. | D2 | M | ✅ `failBox` in plan, exposure, history and exceptions; scan/open errors as dismissable banners; startup error has a retry. |
| 0.5 | Auto-scan on open becomes an explicit button ("Last scan 3 h ago — scan now"); honest duration copy. | D6 | S | ✅ |
| 0.6 | Small fixes: stale comment in `pkg/rule/rule.go`, doc 07 theme and auto-scan claims. ("Ciérrame" and `sysdir_other.go` turned out not to be bugs.) | D7-D10 | S | ✅ |

---

## Phase 1a — Cockpit foundation (Track A)

New console, same server and security model. **Size: XL.**

| # | Task | Size | Done when |
|---|---|---|---|
| 1.1 | **Scaffold** `web/` (Preact + TS + Vite). Build output to `internal/ui/assets/dist/`, embedded; `make ui` and a CI job that fails if the committed bundle is stale. Keep nonce CSP, token header, `textContent`-only rendering of system data. | M | `adarve ui` serves the new shell; CSP and token tests in `internal/ui` still pass. |
| 1.2 | **Information architecture.** Tabs: Overview · Controls · Plan · Exposure · History · Exceptions. The wall stays as the Overview hero and keeps its narrative sentence; the metaphor becomes flavour, not vocabulary. Light/dark following the system with a manual override. | M | One term per concept across console, report and CLI help. |
| 1.3 | **Controls view + detail panel.** Native table of all controls (no iframe) with search, filter (status, severity, category, framework, auto-fixable) and sort; URL-encoded filters. Clicking a row opens a side panel: description, actual vs expected, evidence source, remediation (auto / GPO path / commands), break risk, MITRE/NIST, exception status. | L | Every piece of information in the HTML report is reachable from the console without the iframe. |
| 1.4 | **Scan as a job.** `POST /api/jobs` → id; `GET /api/jobs/{id}/events` (SSE) streams per-rule progress; `DELETE /api/jobs/{id}` cancels. Needs a progress callback in `engine` (rule started/finished). Plan and surface use the same job model. | L | Progress bar with "rule N of M · current category", working cancel, plan cached per (scan id, wave). |
| 1.5 | **Shared constants.** Severity weights, labels and score formula exported from Go (`/api/meta` or a generated JSON) and consumed by both console and HTML report. | S | No duplicated weights in `report.html` and the console. |
| 1.6 | **Exposure view upgrade.** Per-finding fix command (as the surface report already generates), filters, and the same detail panel pattern. | M | Parity with `surface.html`. |
| 1.7 | **Export.** Download JSON, CSV and "print to PDF" of the current filtered view. | S | — |
| 1.8 | **Frontend tests.** Component tests (Vitest) + one Playwright smoke run against `scripts/demo -serve` in CI. | M | CI runs the console end to end on demo data. |

## Phase 1b — Cockpit actions (Track A, needs DEC-2)

**Size: L.** Write **ADR-0012** first. Proposed safety model:

1. **Same privileges, no new ones.** Actions run in the `adarve ui` process.
   If it isn't elevated, action buttons are disabled with the reason and the
   command to relaunch elevated.
2. **Step-up confirmation.** Every mutating request needs a short-lived,
   single-use action nonce from `POST /api/actions/prepare`, which returns
   the exact plan (what changes, wave, break risk). The user confirms in a
   dialog that repeats the plan; the server executes only that prepared
   plan (no client-side parameters accepted at execute time).
3. **Same engine, same guarantees.** The console calls the same
   `remediate.Executor` as the CLI: snapshot, verify, auto-rollback, waves.
4. **Remote access.** For SSH/RDP-affecting changes the dead-man is armed
   as a system task (Phase 0.1), and the console shows a countdown with a
   "Keep these changes" button. If the change breaks the tunnel you are
   using, you can't confirm and it reverts — the existing dead-man design
   already gives this for free.
5. **Audit trail.** Every console action is written to the change history
   with `source: console`, visible in History.
6. **One at a time.** Reuse the server's `busy` lock for every action.

| # | Task | Size | Done when |
|---|---|---|---|
| 1.9 | Exceptions add / remove from the console (reuse CLI validation: reason, owner, max one year). | S | Adding an exception updates the score live; invalid input shows CLI-identical errors. |
| 1.10 | Harden by wave, or a selected subset of controls, with the step-up flow. | M | Apply wave 1 from the console on a lab VM; the change appears in History with its snapshot. |
| 1.11 | Rollback (last change or a chosen one) from History. | S | — |
| 1.12 | `surface fix` from Exposure (Windows). | S | — |
| 1.13 | Security tests: no nonce → 403; reused nonce → 403; cross-origin → 403; non-elevated → actions disabled. | M | Added to `internal/ui` tests. |

---

## Phase 2 — Depth (Track C, parallel to Phase 1)

| # | Task | Size | Done when |
|---|---|---|---|
| 2.1 | **Golden-file lab** (v1.0 blocker): Windows 11, Server 2022, Ubuntu 24.04 in CI; each scan compared to an expected report. | XL | CI fails on any unexpected verdict change. |
| 2.2 | **Framework mapping** (needs DEC-4): CIS / STIG / ENS IDs with benchmark version on the existing 161 rules; per-framework section in the HTML/JSON report; `scan --framework cis-win11-v3` filter. | L | Every rule with a CIS equivalent carries it; report has a framework table. |
| 2.3 | **New probes:** `userrights` (Windows, readable SIDs), `auditd_rules`, `pam`. | L | Each probe fuzzed and covered like the existing parsers. |
| 2.4 | **Linux catalog gaps:** auditd rule content, pam_faillock / pwquality, SUID / world-writable / unowned files, GRUB password, AIDE, TMOUT, login banner. | L | ~+40 rules, with actions where safe. |
| 2.5 | **Windows catalog gaps:** user rights assignments, AppLocker/WDAC presence, BitLocker data drives, patch level via a whitelisted `ps` query, Edge baseline, Office macros. | L | ~+50 rules. |
| 2.6 | **Linux workstation profile** and role-aware profile selection. | M | A Ubuntu desktop gets `linux-workstation-l1` by default (fixes D5). |
| 2.7 | **CI outputs:** `scan --fail-on high`, SARIF and CSV output. | M | Sample GitHub Actions workflow in `deploy/`. |
| 2.8 | **Rule authoring:** `adarve rules new` (scaffold) and `rules test` (fixtures + simulated probe). | M | A new rule can be written and tested without a real machine. |
| 2.9 | **`surface fix` on Linux** (ufw, firewalld, nftables) with snapshot → verify → rollback → dead-man. | L | Parity with Windows. |

---

## Phase 3 — v1.0

- 2.1 golden lab green, zero known false positives.
- GitHub repository renamed to `adarve` (Bastion migration already in code).
- Phase 0 and 1 shipped; ADR-0012 accepted.
- External security review of the binary and the console (now that it
  writes).
- Release notes, updated screenshots and GIF.

## Phase 4 — Fleet (Track B)

Only after v1.0. Builds on the cockpit instead of a new frontend.

| # | Task | Size |
|---|---|---|
| 4.1 | `adarve agent` (Windows service / systemd), enrollment token + mTLS, pushes frozen `report/v1` and `surface/v1` JSON. | XL |
| 4.2 | `adarve-server` (Go + PostgreSQL), REST API, host inventory, history. | XL |
| 4.3 | Console in fleet mode: host switcher, fleet overview (score distribution, worst hosts, most-failed controls), per-host view = the Phase 1 cockpit. | L |
| 4.4 | Auth: OIDC SSO, RBAC, four-eyes approval for harden/rollback across hosts. | L |
| 4.5 | Deployment rings with health gates. | L |

---

## Suggested order of PRs

1. `fix/phase0-safety` — 0.1, 0.2, 0.3, 0.6
2. `fix/console-honest-errors` — 0.4, 0.5 (on the current console, so the
   fix ships before the rewrite)
3. `docs/adr-0012` — DEC-2 and DEC-3 written down
4. `feat/console-scaffold` — 1.1, 1.2, 1.5
5. `feat/console-controls` — 1.3, 1.7
6. `feat/scan-jobs` — 1.4
7. `feat/console-exposure` — 1.6, 1.8
8. `feat/console-actions` — 1.9-1.13
9. In parallel from step 3 onwards: 2.6 → 2.7 → 2.3 → 2.4/2.5 → 2.2 → 2.1
