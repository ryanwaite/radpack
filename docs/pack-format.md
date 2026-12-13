# Pack manifests and installation records

## Portable pack formats v1 and v2

A pack is a directory containing exactly `radpack.json` and the declared payload
files beneath `overlay/`. No archive extraction or install scripts are involved.
Unknown manifest fields, undeclared files/directories, symlinks, special files,
unsafe paths, and case-colliding paths are rejected.

```text
my-app/
  radpack.json
  overlay/
    .radius/
      app.bicep
      bicepconfig.json
    src/
      frontend/
        nginx.conf
```

The manifest has this shape (hash placeholders below are illustrative):

```json
{
  "formatVersion": 1,
  "name": "my-app",
  "upstream": {
    "repository": "https://github.com/example/my-app.git",
    "commit": "<40 lowercase hexadecimal characters>"
  },
  "application": ".radius/app.bicep",
  "radiusVersion": "0.60.0",
  "files": [
    {
      "path": ".radius/app.bicep",
      "operation": "add",
      "before": null,
      "after": {
        "sha256": "<64 lowercase hexadecimal characters>",
        "mode": "100644"
      }
    }
  ]
}
```

`radiusVersion` is a nullable release annotation. Create infers it from the
nearest compiler configuration's `extensions.radius` registry tag. If that does
not identify an exact release, a sibling `app.origin.json` can supply it only when
its `appBicepHash` matches the Radius-normalized model (CRLF to LF, trailing
spaces/tabs removed from lines, trailing whitespace trimmed). A compiler pin
takes precedence when the two sources disagree. An explicit `--radius-version` (or non-null version in
an in-repository descriptor) overrides detection with a visible warning on conflict.

Mutable tags and local extension paths are not exact release evidence. When no
exact release can be established, the field remains `null`. Detection sources,
origin status, and warnings appear in the export review, not as new portable
manifest fields. They are included in the review approval hash. Existing v1
manifests remain readable without conversion.

Install compares the annotation with the local Radius CLI release and reports
differences as warnings only. Missing or unverifiable local versions never prevent
installation. The annotation is not an automatically verified compatibility claim.
The application path must be `.radius/app.bicep` or `app.bicep`.

Every selected file has a `before` fingerprint from the upstream Git blob and an
`after` fingerprint from the prepared working tree. A fingerprint contains a
SHA-256 of the exact bytes and Git mode `100644` or `100755`.

| Operation | Before | After | Overlay payload |
| --- | --- | --- | --- |
| `add` | `null` | Fingerprint | Required |
| `replace` | Fingerprint | Different fingerprint | Required |
| `delete` | Fingerprint | `null` | Absent |
| `retain` | Fingerprint | Identical fingerprint | Absent |

Unchanged selected files are recorded as `retain`. This lets the same format
support assets that already live in the upstream application repository, and
binds local dependencies to the pinned revision without copying them.

### Recipe roles in v2

Version 2 adds an `integration` object to the portable manifest. Its fields are
required arrays, and at least one entry point must be declared. This fragment
shows the additional fields; all other manifest fields and file operations
remain required:

```json
{
  "formatVersion": 2,
  "integration": {
    "recipes": [".radius/recipes/rabbitmq.bicep"],
    "recipePacks": [".radius/recipe-packs/azure.bicep"]
  }
}
```

Every entry must identify an exact installed file in `files`, with a non-null
`after` fingerprint. Duplicate paths, case aliases, and assigning both roles to
one file are rejected. Recipe entry points support `.bicep`, `.tf`, and `.tf.json`.
Recipe-pack entry points support Bicep declarations of `Radius.Core/recipePacks`.
The declaration check is not a compiler or proof of runtime behavior.

Create accepts repeated `--recipe` and `--recipe-pack` file options. It also
recognizes the standard sibling `custom-recipe-pack.bicep` as a pack entry point.
When any roles are present, it emits v2. Without roles it continues to emit v1.
V1 forbids non-null integration metadata; older readers reject v2 instead of
silently omitting its semantics.

An explicitly declared reusable recipe pack may use the filename
`radius-recipe-pack.bicep`, which is otherwise reserved for generated deployment
material. This exception applies only to the exact declared path. Forbidden
parent directories, credentials, environment-resource declarations, and other
content checks still apply. It is not a general exclusion bypass.

Roles survive installation and desktop handoffs as part of the manifest and
receipt. They do not cause registration or attachment to a Radius environment.
Consumers still perform those actions through Radius with their own inputs.

Model-only packs do not require recipe roles. They can carry `app.bicep`,
`app.origin.json`, `custom-types.yaml`, `custom-types.tgz`, compiler configuration,
and required local dependencies in v1. Format v2 identifies recipe roles, not a
later modeling stage. Either format preserves the origin sidecar as an ordinary
reviewed file; Radpack never rewrites its claims or invents missing evidence.

File operations are sorted by their case-sensitive paths on export. Paths use
forward slashes, contain printable ASCII only, and are relative to the application checkout. Parent traversal,
absolute paths, `.git` segments, Windows device names, alternative data streams,
Git short-name aliases, and overlapping file/parent paths are prohibited.

## Review and integrity

The preview's approval SHA covers the manifest, excluded-file inventory,
unselected-file inventory, policy blockers, Radius version evidence,
build-source warnings, and the structured readiness assessment. Publication rechecks that SHA and
the selected payload fingerprints. A fresh create invocation recomputes the review
from the current working tree; a prior approval cannot silently approve new bytes.

Interactive confirmation uses that same review hash internally. The CLI
recalculates the review after the user's answer and refuses to write if its
contents changed. `--dry-run` and noninteractive previews expose the hash for
explicit `--approve` use. Input and output must both be terminals for prompts;
EOF and the default answer cancel the export.

The CLI can infer the source commit from a published checkout HEAD. It verifies
fetchability in a scratch Git database before proposing the pack. Multiple
source repositories and unconfirmed local commits require an explicit choice
(flags in automation, questions in a terminal). The portable manifest still
records a canonical repository URL and exact commit, not a mutable branch name.

Payloads are full resulting files, not patches. Original content is represented
only by its fingerprint, so deleting a credential from a source file does not
copy that credential into a diff's removed lines.

Installation checks the entire pack before creating a destination, then verifies
every upstream precondition before applying any changes. All retained files are
also scanned against the portable-content policy after cloning.

## In-repository asset manifest

Applications can keep the integration upstream without duplicating `.radius/`
files in an overlay. Place this descriptor at `.radpack/radpack.json`, or in a
directory explicitly selected with `--pack-path`:

```json
{
  "formatVersion": 1,
  "kind": "in-repository",
  "name": "my-app",
  "application": ".radius/app.bicep",
  "radiusVersion": "0.60.0",
  "assets": [
    ".radius/app.bicep",
    ".radius/bicepconfig.json",
    ".radius/custom-recipe-pack.bicep"
  ]
}
```

List only assets that actually exist. Paths are relative to the **application
repository root**, not the descriptor directory. The explicit `application`
must appear in `assets` and match the model discovered in the checkout.
Standard companion assets and literal local dependencies are collected using
the same portability policy as `create`. Arbitrary lifecycle hooks and unknown
descriptor fields are not supported.

The descriptor intentionally has no commit field: a file cannot name the commit
that contains its own final bytes. Discovery resolves the default branch once;
that exact commit is both the reference application revision and the pack source.
Radpack materializes a portable manifest using `retain` entries for the existing
files and records the descriptor's original hash and location in the receipt.
The portable materialization is stored locally for inspection and verification;
there is no duplicated overlay committed upstream.

An in-repository descriptor may also use `formatVersion: 2` and the same
`integration` object to declare recipe and recipe-pack entry points. Its other
fields are unchanged. Role paths are repository-root-relative and are added to
the selected asset inventory. A v2 descriptor requires integration metadata;
a v1 descriptor must not supply it. Discovery applies the same portability and
content checks as create.

An external portable pack still pins its own upstream reference commit. These
two forms are distinguished by the descriptor's `kind: "in-repository"` field.
`--pack` selects a portable pack directory; `--pack-path` selects an in-repository
descriptor directory. A GitHub tree URL selects a portable external pack, not a
descriptor for a different application.

## Bundled catalog

`catalog.json` maps lowercase application identities to immutable external pack
locations. It ships with the CLI; it is not downloaded from a mutable catalog at
installation time.

```json
{
  "formatVersion": 1,
  "applications": {
    "example/my-app": "https://github.com/example/packs/tree/<40-character-commit>/contrib/my-app"
  }
}
```

The initial catalog is empty. Add entries only for real packs. An explicit
override takes precedence, then an in-repository descriptor, then the catalog.
Malformed or unsafe sources do not trigger fallback. Source repository identity
must match the application's identity (case-insensitive).

## Installation receipt v2

The receipt describes the assembled checkout. With direct `--no-open` installation
it lives in Radpack's new clone. With the desktop flow it is written to the
app-created worktree only after consented application. The initial source clone
stays clean; pending request and claim data live outside the repository and are
not portable pack fields. See [the handoff protocol](copilot-handoff.md).

New installations write `.radpack/install.json` with:

```json
{
  "formatVersion": 2,
  "packManifestSha256": "<hash of the exact radpack.json bytes>",
  "manifest": "<the parsed portable manifest object>",
  "applicationCommit": "<exact installed application commit>",
  "packSource": {
    "kind": "github",
    "repository": "https://github.com/example/packs.git",
    "commit": "<exact pack repository commit>",
    "path": "contrib/my-app",
    "manifestSha256": "<hash of the source manifest bytes>"
  },
  "status": "installed",
  "files": [
    {
      "path": ".radius/app.bicep",
      "after": { "sha256": "<exact installed bytes>", "mode": "100644" }
    }
  ],
  "metadata": [
    {
      "path": ".radpack/pack/radpack.json",
      "sha256": "<exact saved bytes>"
    }
  ]
}
```

`packSource.kind` is `local`, `github`, or `in-repository`. Local sources record
the manifest hash without copying a machine-specific absolute path. GitHub and
in-repository sources record repository, commit, path, and manifest hash. For an
in-repository source, that hash identifies the descriptor, not the materialized
portable manifest (whose hash is in `packManifestSha256`).

`files` records the installed snapshot; `after: null` means the file is absent.
`metadata` hashes all generated receipt-adjacent files, including the saved pack.
It does not hash the receipt itself. This is corruption detection, not an
authenticated journal; a party able to rewrite all hashes can forge the record.
Legacy v1 receipts remain verifiable when their original pack directory is supplied.

Matching installations have status `installed` and use the pack reference commit.
Latest installations always have status `adaptation-required`, even if no conflicts
were found or latest equals the reference. Their source commit may differ from
the reference. They preserve changed/deleted upstream files rather than applying
stale overlays to them. Original portable assets, changed-path inventory, and
explicit human/Radius instructions are saved alongside the receipt.

No automatic model validator or deployment verifier is invoked, and there is no
status-promotion command. The only statuses emitted by this CLI are `installed`
and `adaptation-required`; neither is a claim of model or deployment validity.

This receipt is local provenance, not credential storage or cloud deployment state.
Checksums are not signatures. Changing both a payload and its manifest can create
a different valid pack; distribution still requires publisher trust.

Plan and Complete may legitimately change an installed model. The receipt still
describes the original snapshot: `verify` and installed `report` reject changed
HEAD or file bytes rather than silently updating it. A normalized origin match
does not excuse an exact-byte installation mismatch. This version does not
record or certify subsequent derivations.

## Portability contract

The pack describes an application, not an environment instance. Consumers provide
their environment identifier, cloud identity, infrastructure selections, registry
credentials, and application secrets through Radius.

Reusable recipe definitions and required inputs may be included. Concrete
environment resources, generated provider-pack copies, credentials, state, and
deployment-specific parameter values must not be included. The parser and policy
in `internal/radpack/pack.go`, `internal/radpack/types.go`, and
`internal/radpack/policy.go` are authoritative for formats v1/v2. The native Go
implementation preserves original v1 packs and receipt formats, while v2 adds
explicit recipe roles. JSON parsers reject duplicate keys, unknown fields, missing required fields,
and invalid field types; raw JSON values are not echoed in errors.

Review approval hashes are temporary approvals for the current CLI's preview,
not part of the portable manifest contract. Re-run the preview after upgrading
implementations before approving an export.

Custom-type `.tgz` payloads are carried intact but inspected without extraction
before export/import. Members must be safe, non-sensitive UTF-8 regular files or
directories. Radius's Bicep extension wrapper may additionally contain a
top-level regular `types.tgz`, whose members are inspected under the same policy.
Only that single nested layer is supported; arbitrary binary payloads are not.
Both layers share the 32 MiB decompressed-byte budget and 1,000-entry limit;
each individual member remains limited to 8 MiB. Paths, metadata, credentials,
and archive contents are checked at both layers without extracting files.

This version deliberately has no lifecycle hooks, remote mutable catalog, automatic
semantic merging/agent invocation, or provider certification field. Future format
changes must preserve the environment boundary and fail closed on unsupported
versions rather than guessing their meaning.

## Agent reports

`create --json` produces a versioned report with `reportVersion: 1`,
`command: "create"`, `status`, `stage`, `output`, `reviewSha256`, `review`, and
`diagnostics` (fields unavailable before planning are omitted). The review is
the same object bound by the approval hash in interactive creation.

Statuses are `awaiting-review`, `saved`, and `blocked`. If saving succeeds but
scratch cleanup fails, status is `saved-with-cleanup-error`; the output must not
be overwritten by a blind retry. Source ambiguity, model absence, and policy
failures return nonzero with a machine-readable diagnostic and next action.
Invalid command syntax is rejected before a report can be produced.

A resumed URL-authoring save can instead report `saved-with-checkpoint-error`
when the pack was written but its workflow completion could not be recorded.
Inspect the existing output rather than blindly recreating it.

`report <pack-directory>` and `report --directory <installed-checkout>` emit
`reportVersion: 1`, `command: "report"`, pack hash, application revision, portable
format version, file-verification state, installation status, `modelEvidence`,
and `readiness`.
The installed form first verifies the recorded snapshot and assesses its actual
selected-source delta, including preserved latest-mode conflicts.

The create review also includes `modelEvidence`, bound by the review approval
hash. This additive report field does not change portable manifest or receipt
formats. It has:

| Field | Meaning |
| --- | --- |
| `originStatus` | `not-recorded`, `not-inspected`, `invalid-origin`, `model-hash-mismatch`, or `model-hash-matches` |
| `stage` | `model`, `plan`, or `complete` only from a usable, matching origin; otherwise `unknown` |
| `provider` | Optional recorded provider token, not verified compatibility |
| `warnings` | Missing evidence, ignored claims, and limits on interpretation |

Model evidence requires a nonempty generation timestamp, full source commit,
and matching Radius-normalized model hash. Unknown origin fields are tolerated
because Radius owns the sidecar schema; malformed JSON, duplicate fields, and
unusable known fields do not establish evidence. Unknown stages remain unknown,
including legacy single-stage origins. No claim is promoted to "complete" from
file existence, a recipe role, or an unrecognized stage. A Model-stage origin can
retain a previous provider and later-stage content.

Unstored retained model/origin content is `not-inspected`, not missing or valid.
A matching origin reports the author's claim only: Radpack does not rerun phase
checks, compare source changes, verify supporting compiler/type/recipe
dependencies against that claim, or establish runtime/deployment success.
All manifest, receipt, and handoff integrity hashes continue to cover exact bytes.

Readiness has a deliberately limited `analysisScope`:
`literal-references-in-selected-bicep-files`. Build statuses are
`not-assessed`, `review-required`, `requires-source-assembly`, or
`reference-checks-passed`. No status claims a build or deployment succeeded.
Each issue has a stable code, phase, optional file, message, and next action.

Recipe-source checks distinguish immutable Git SHAs and OCI digests from tags,
dynamic values, and unrecognized references. Registry accessibility, recipe
execution, and complete Terraform dependency resolution are not checked.
Credentials remain `not-inspected`, recipe registration `not-checked`,
compilation and deployment verification `not-performed`. Source access failures
are not relabeled as missing credentials.

Pack-only reporting does not fetch retained source files. Their absent contents
produce `retained-content-not-inspected` findings instead of an inferred pass.
Reporting, saving, and publication remain separate: none of these commands
publishes a pack, a recipe, or prepared application source.

## URL-first authoring records

`create <GitHub URL>` clones a new source checkout, resolves an exact published
starting commit, and writes `radpack-authoring/request.json` inside its Git
common directory. This is local Git metadata, not `.radpack/` application
content. Git does not push it and Radpack never packages it. Linked worktrees
share this record.

The version 1 authoring record contains the original `upstream` repository and
commit, canonical `sourceDirectory` and `commonDirectory`, absolute pack `output`,
pack `name`, nullable `radiusVersion`, explicit `include` paths, recipe/recipe-pack
selections under `integration`, and `createdAt`. It contains no cloud environment
or credential data. The recorded baseline stays fixed after upstream or local
branches advance.

`radpack-authoring/deployment-choice.json` separately records `formatVersion: 1`,
`mode` (`independent`, `fork`, `source`, `skip`, or legacy `auto`), an optional fork
`name` (empty when unspecified), and optional independent `repository` and
`public` fields. Omitted/false `public` means private. New URL workflows persist
`skip` and proceed directly to modeling without deployment-repository API calls.
An explicit `--independent`, `--repository`, `--public`, or `--private` selects
independent setup. Legacy records without this file still use independent setup.
Existing records retain their choice,
including the legacy administrator-first `auto` policy. A terminal decline or
`--no-fork` persists `skip`. EOF preserves the pending choice. This record is
local Git metadata and never part of a portable pack.

When explicitly selected before saving, `independent` reviews a private
source-snapshot repository without using upstream administrator or fork APIs.
`--public` explicitly selects
public visibility; `--private` restores private selection before an operation
is recorded. Neither flag changes a live repository's visibility.
A default-name collision requires explicit `--repository`;
only an empty, independently owned and administered personal repository with
matching visibility can be reused. Approval is `--repository-approve <sha>` or
explicit terminal yes after a default-no source-publication review.

`fork` reviews the personal fork without checking upstream
administrator permission. `--use-source` records `source`, which requires an
active source administrable by the selected account. Missing or unknown access
returns `awaiting-github-access`, without falling back to a fork. Legacy `auto`
still checks source administration first, offering a fork only when metadata
establishes the source is unsuitable. No mode bypasses GitHub authorization
for fork creation or authorizes mutation by itself. Terminal confirmation
or `--resume --fork-approve <sha>` delegates to the existing fork operation,
including its review hash, journal, and identity checks. `--approve` remains
pack-save approval only. Pending/completed deployment bindings take precedence
over a remembered skip; explicit `--no-fork` or `--use-source` cannot abandon
such a binding. `--independent` switches a workflow with no binding to snapshot
publication; pending or ready fork bindings cannot silently be converted.
`--fork` explicitly selects the optional fork path.

The interactive create fork prompt names the action and repository and defaults
to yes (`[Y/n]`): Enter approves the displayed review. Explicit `n`/`no` skips
when no operation is pending. EOF and cancellation do not approve. JSON and
redirected invocations still require `--fork-approve`; pack-save and standalone
fork confirmations retain their default-no behavior.

`create --resume <checkout>` validates that record and the clone identity. A
linked worktree can be selected with `--source`, or by giving its path directly
to `--resume`. Multiple linked checkouts require an explicit choice; the tool
never assumes the original clone contains the author's later Radius work.
Selecting an unrelated clone is refused.

The workflow saves progress before prompting for Radification. Closing stdin,
exiting the terminal, or pressing q preserves the checkout. Pressing Enter
rechecks the model and available worktrees, then uses the existing pack-review
and approval path. No scripts, agent prompts, environment creation, or publishing
are triggered by that pause or continuation.

URL-started JSON/redirected invocations return immediately with
`awaiting-radification` and `repositorySetup.status: "skipped"` by default.
Opted-in repository setup may instead return `awaiting-repository-approval`,
`awaiting-fork-approval`, or `awaiting-github-access`.
Resume can also return `awaiting-deployment-choice`, `awaiting-radification`,
`awaiting-worktree-selection`, or the existing create review report. Read-only
`--resume ... --status` never probes GitHub or changes the deployment choice.
It first reports locally unresolved setup, then reports `ready-for-review` when
setup is recorded as complete/skipped and a model file is present; this is not
policy, compiler, or deployment validation. A source-admin observation is not
cached as authorization: without a binding or skip, status reports
`awaiting-deployment-choice` and normal resume rechecks the account.

Authoring reports have `reportVersion: 1`, `command: "create"`, `status`, `stage`,
`source`, `application` (original repository/commit), `output`, optional selected
`worktree`, available `worktrees`, `resumeArgs`, and structured diagnostics.
Optional `repositorySetup` contains setup `status`, `repository`, `reviewSha256`,
the complete fork `review` or independent `publicationReview`, `message`, and
`nextAction` when applicable. Independent reviews bind source tree/file hashes,
destination visibility and ID (if existing), selected account, local HEAD/branch,
original remotes, affected worktrees, and publication warnings. Its
`ready` status identifies the chosen repository, not full deployment readiness.
`publication` and `deploymentVerification` are `not-performed`; `credentials`
is `not-inspected`. `publication` describes pack publication.
`repositorySetup.sourcePublication` separately reports initial snapshot
publication as `not-performed`, `unconfirmed` (a push was attempted but setup
has not completed), or `confirmed`. Terminal responses do not need to be
parsed by an agent.

Review/save is serialized with a Git-local `review.lock`. A process interruption
may leave that file behind; inspect the process and output before manually
removing it. It is not automatically discarded on another process's behalf.

After save, `saved.json` records its format version, output path, manifest hash,
approved review hash, and authoring worktree. Resume verifies the saved pack and
reports `saved` without creating another output. A missing, tampered, or relocated
record/output fails visibly. To create a different pack after completion, use the
ordinary existing-checkout create flow. This version does not move an authoring
workflow automatically when its original clone is relocated or deleted.

## Local deployment repository binding

A deployment repository is not a new application source. Repository setup
records its choice in `radpack-deployment.json` inside the clone's Git common
directory, shared by linked worktrees. It never writes the binding into an
application file, portable manifest, or installed receipt.

The version 1 binding records canonical Git common directory, original
application repository/commit, personal deployment repository, GitHub account
login/ID, verified destination repository ID, reviewed remote URLs, approval
hash, operation status (`pending` or `ready`), and whether fork creation has
already been requested. It stores no credential or environment values.

Independent bindings add `kind: "independent"`, `private`, `snapshotTree`,
`snapshotCommit`, `pushAttempted`, and the hash-bound `publicationReview`.
Legacy bindings without `kind` retain fork semantics. The root snapshot uses
the pinned source tree unchanged and a commit message identifying its upstream
repository/commit; configured Git signing is honored, without unsigned fallback.
It is retained at `refs/radpack/publication/<review-sha>` for recovery. No local
worktree changes, upstream history, unrelated refs, or tags are published.

Source inspection blocks high-confidence credential signatures, symlinks,
submodules, LFS pointers, unsupported paths, files over 8 MiB, and snapshots over
32 MiB. Other source-content findings are explicit review warnings, with values
withheld. Binary contents are checked for known signatures, not fully interpreted.
All original license and notice files remain in the unchanged tree; Radpack
does not certify redistribution rights.

For initial snapshot publication only, text URLs with the literal tutorial pair
`username:password` and an exact loopback host (`localhost`, `127.0.0.1`, `::1`)
produce a review warning instead of a credential-URL blocker. Every matching
URL must qualify; other token/key signatures still block independently.
Portable pack inspection is unchanged.

Independent creation uses `POST user/repos`. Only a successful response with a
repository ID binds a newly created destination. An ambiguous response without
that identity cannot be recovered merely by finding a matching name: manual
inspection is required and no second creation request is sent. Confirmed IDs
and visibility are checked before publication. An explicitly selected existing
repository must be empty. Actions are disabled by an approved PUT and verified
disabled before pushing, then checked again before completing setup.

The only push is the new root commit to `refs/heads/radpack-authoring`, with an
explicit empty-ref lease and automatic tag/submodule pushes disabled. A conflicting
destination is refused, never overwritten. Retry recognizes only the recorded
commit and expected ref after a recorded push attempt. The local checkout
switches to a new branch tracking that remote branch; the previous local branch
and uncommitted files remain. The committed tree must match the original
baseline before starting setup, and an existing local authoring branch is not
overwritten. Normal future authoring commits can then be pushed without changing
the independent history. Ready resumes recheck identity/remotes but do not
disable Actions again, publish source again, or switch branches.

The following creation behavior applies to the optional fork path:

Setup writes the pending record before GitHub mutation. Ambiguous creation
results are reconciled by reading the expected personal repository rather than
repeating the request. Explicit creation refusals (401, 403, 404, or 422) release
the local pending record because neither the fork nor local routing was changed;
the user can correct access or choose another name and review again. A known repository ID
cannot silently be replaced by a newly created repository with the same name.
An exclusive Git-local `radpack-fork.lock` prevents concurrent setup; interrupted
locks require inspection rather than automatic removal.

After verifying fork ownership, ancestry, administrator permission, and baseline
availability, setup preserves the original application as `upstream` and sets
the approved personal fork as `origin`. Remotes with conflicting URLs or explicit
push routing are refused. Partial local remote updates can be resumed only if
they match the recorded before/after values.

Verification permits a different origin only with a valid ready binding and
the exact recorded source/deployment remotes. Packs and receipts still carry
the original application identity. Changing origin manually does not disable
this invariant. Pending bindings refuse normal packaging/verification until the
repository operation is resolved.

The handoff status may include an optional `deploymentRepository` URL alongside
the original `repository`. A changed deployment binding changes a pending review
hash. Radius should use its refreshed workspace repository selection for
environment setup, not reinterpret the pack's original application identity.
Existing protocol consumers may ignore this added display field.

Repository setup does not configure clouds. A user must explicitly
reopen the same Radius canvas instance with the explicit deployment repository and
environment page, then obtain new readiness/selection evidence before
creating environments. OIDC identity, workflows, and state packages belong to
that selected deployment repository. Optional fork setup does not push prepared
source or change Actions policy. Independent setup publishes the approved
snapshot and leaves Actions disabled; enabling Actions and cloud setup remain
separate user decisions. Neither path creates or modifies environments.
