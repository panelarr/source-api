# The source API

`panelarr.source.v1` ([proto](../proto/panelarr/source/v1/source_plugin.proto)) is what every source plugin implements. The proto comments are the reference; this page gives the overview.

## Concepts

- **Plugin:** one process (or remote endpoint). `GetInfo` describes it: identity, version, capabilities, limits, the configuration it expects (a JSON Schema) and the common services it can use (network profiles, solvers).
- **Source:** a catalogue inside a plugin, e.g. one site in one language. `ListSources` and `GetSource` list them with their capabilities and health.
- **Series, chapters, pages:** browse with `Popular`, `Latest` and `Search` (with typed filters from `GetFilters`); then `GetSeries`, `ListChapters`, `ListPages`, and `FetchImage` streams a page's bytes.
- **Keys are opaque:** series keys, chapter keys and page refs are chosen by the plugin. Callers store them and pass them back unchanged, and never parse them.
- **Settings:** per source, as JSON Schema plus values (`GetSettingsSchema`, `GetSettings`, `SetSettings`).
- **Network profiles:** the host owns proxies, solvers and rate limits, and pushes the profile for each source with `SetNetworkProfile`.

## Compat IDs

A source can say which IDs it has in other apps' ecosystems: `Source.compat_ids`, as `"<scheme>:<id>"` (e.g. `"mihon:1234567890"`; the scheme matches `^[a-z0-9-]+$`). Hosts use them to recognise the source in data imported from those apps, such as a backup with reading history. They're optional: set only the schemes you know to be right. The API doesn't interpret schemes, and two plugins may claim the same ID, so hosts that look sources up by compat ID decide which one wins. `PackageSource.compat_ids` lists the same IDs for a package's sources before it's installed, so a host can tell which package would provide a source it's looking for. In Go, `plugin.CompatID(scheme, id)` builds one and `plugin.CompatIDPattern` checks one.

## Packages and languages

Plugins that host many sites (Mihon extensions, say) declare the `PACKAGES` capability. Hosts then show an Extensions list for them: `ListPackages` (with search and language, installed, updates and origin filters), `GetPackage`, `InstallPackage`, `UpdatePackage`, `UninstallPackage` and `SetPackageSettings`. Plugins without the capability answer `UNIMPLEMENTED`.

- **Package IDs** match `^[A-Za-z0-9][A-Za-z0-9._-]*$`: never a `:`, which HTTP paths read as a verb (`:install`).
- **Install and update are synchronous** and can take minutes, so give them a long deadline. They're idempotent: the installed version again answers OK. A cancelled call either finishes or leaves the previous state; never half a package. Uninstalling a package that isn't installed answers OK.
- **Languages** decide which sources exist, at two levels: the plugin's own setting (part of its configuration) and each package's `enabled_langs`. Empty means all at that level. A source is listed only when its language passes both, and calls to any other source answer `NOT_FOUND`. `"all"` and `"multi"` are languages like any other: name them to keep multi-language sources.
- `Source.package_id` names the package a listed source comes from; `PackageSource.available` says whether a package's source passes the languages.
- Failures of the package's origin carry `STORE_FETCH_FAILED` (UNAVAILABLE) or `STORE_INVALID` (FAILED_PRECONDITION).
- **Origins** are where packages come from (extension stores, say): `ListOrigins` shows each with its URL, last refresh, error, package count and pinned signing key, and `RefreshOrigin` fetches one again. `PackageOffer.origin_id` names them, and their IDs follow the package ID rule.
- **Package details:** an installed package can carry `details` for an admin to check: signing fingerprint, the plugin API version it was built against, when and from which origin it was installed, and its file's SHA-256. Why it doesn't work is in `error`.
- **`ReloadPackage`** loads an installed package again without downloading anything: it retries a package that failed to load and applies settings the package reads only at start. `UpdatePackage` doesn't, when the package is up to date.

## Health checks

Plugins that check their sources on a schedule declare `HEALTH_CHECKS`. They report each source's last check in `Source.health`, and `SetSourceHealthCheck(source_id, enabled)` turns a source's scheduled checks off or on again (`SourceHealth.checks_disabled` shows it). Checking now, and the schedule, are the plugin's jobs, when it has the `JOBS` capability.

## Jobs

Plugins with background work (refreshing what they can install, checking their sources) declare the `JOBS` capability. Hosts then show it in their Jobs view: `ListJobs`, `GetJob`, `ListJobRuns`, `GetJobRun`, `RunJob` and `CancelJobRun`. Plugins without the capability answer `UNIMPLEMENTED`.

The jobs and runs are messages of `panelarr.jobs.v1` ([proto](../proto/panelarr/jobs/v1/jobs.proto)), the model Panelarr's services share, so one view can show them all:

- **Job IDs** match `^[a-z0-9][a-z0-9._-]*$`: never a `:`, for the same reason as package IDs (`:run`).
- **One run at a time.** `RunJob` returns once the run has started; follow it with `GetJobRun`. Starting a running job fails with `ALREADY_EXISTS`, reason `ALREADY_RUNNING` (metadata `current_run_id`) and a `JobAlreadyRunning` detail. A scheduled run that finds its job busy is recorded as `SKIPPED`.
- **Params** are declared on the job (`bool`, `int`, `string`, `string_list`, with defaults and choices). Scheduled runs use the defaults; a run that leaves a param out gets its default. `RunJobRequest.on_behalf_of` names who asked the host, and becomes the run's `triggered_by`.
- **Disabled jobs:** a job's `disabled_reason`, when set, says why it can't run now (worked out by the plugin as things change). Starting it answers `FAILED_PRECONDITION`, reason `JOB_DISABLED` (metadata `job_id`), and its schedule doesn't fire: `next_run_at` is unset while `schedule.enabled` stays as configured. Hosts show the reason.
- Cancelling a run that isn't running, or of a job that isn't `cancellable`, answers `FAILED_PRECONDITION`. Unknown jobs and runs answer `NOT_FOUND`.

## Restarts and network profiles

A plugin keeps what a host sent it in memory, unless it stores it itself. A host can tell that a plugin was restarted and set it up again:

- **`HealthResponse.instance_id`** changes whenever the plugin starts and stays the same while it runs. A host that sees a new value pushes the plugin's configuration and network profiles again.
- **`panelarr-expect-instance`** is a request header (gRPC metadata) in which the host names the ID it means a call for. A plugin that is no longer that instance refuses the call, so the host can set it up and repeat it ([hosting.md](hosting.md#restarts-and-instances)).

The Go SDK does the plugin's part for every plugin: it adds a random ID per process (a plugin that sets its own keeps it) and checks the header before the plugin's code runs. A plugin written without it must do all of this:

1. **Fill in `instance_id`** in every `Health` answer, with a new random value at every start. It is 1 to 128 visible ASCII characters (`0x21` to `0x7E`), without commas.
2. **Check the header on every method**, unary and streaming, over every protocol the plugin serves, except `Health` and `GetInfo`, which are never checked. Check it before doing anything; for `FetchImage`, before the first message.
3. **No header, no check.** An empty header is refused. A header sent with several values is refused unless every one of them is the current ID.
4. **Accept only the current ID:** the one in the latest `Health` answer. There is no grace period for an older one, and before the first answer no ID is current. When `Health` calls overlap, the answer to a call that began earlier must not replace the ID of one that began later.
5. **Refuse with `FAILED_PRECONDITION`** and a `google.rpc.ErrorInfo` with reason `INSTANCE_CHANGED` and domain `panelarr.plugin`, the same for every kind of Panelarr plugin.
6. **Check extra HTTP routes too** (icons, say) when a request to one carries the header, by the same rules. Refuse with status `412` and the response header `panelarr-error-reason: INSTANCE_CHANGED`. The Go SDK does it for the routes it is given (`plugin.WithRoutes`, or the routes of `plugin.NewHandler`). Routes mounted anywhere else have to do it themselves: compare the header with the ID your last `Health` answer gave.

A plugin that forwards to a backend and builds its ID from the backend's compares with the ID it answered, and doesn't pass the host's header on to the backend. It learns of a restarted backend through `Health`; when it notices one earlier, it returns the refusal itself for a call it hasn't acted on (`plugin.ErrInstanceChanged()` in Go) until a `Health` answer has carried the new ID.

Two more rules hold for every plugin:

- **One plugin process per address.** Several copies behind one address each have their own ID and their own configuration and profiles, which isn't supported.
- **A plugin that takes network profiles makes no requests to a source before the host has sent that source's profile:** not at start-up, and not while answering `Health`, `GetInfo`, `SetConfig` or `ListSources`, which all come before the profiles. A host may send no profile for a source that needs none; a later call for that source is then free to make requests.

- **`GetNetworkProfile(source_id)`** (optional) says which profile a source uses now and where it comes from: `PUSHED` (by a host), `PLUGIN` (the plugin's own configuration) or `NONE` (direct). Proxy passwords come back empty. A pushed profile wins over the plugin's own; removing it (`SetNetworkProfile` without a profile) falls back to the plugin's.

## Errors

Errors are gRPC status codes. When the upstream source is the problem, the status carries a `google.rpc.ErrorInfo` with domain `source.panelarr` and a reason from `ErrorReason` without its prefix: `CLOUDFLARE_CHALLENGE`, `RATE_LIMITED` (with a `google.rpc.RetryInfo`), `SOURCE_DOWN`, `NOT_FOUND`, `LOGIN_REQUIRED`, `UNSUPPORTED`, for packages `STORE_FETCH_FAILED` and `STORE_INVALID`, and for jobs `ALREADY_RUNNING` and `JOB_DISABLED`. `INSTANCE_CHANGED` (FAILED_PRECONDITION) is about the plugin itself and has the domain `panelarr.plugin`: see [restarts](#restarts-and-network-profiles).

## Wire

gRPC is the canonical wire: every plugin must speak it, and hosts call plugins over it. The `google.api.http` annotations define an HTTP/JSON mapping ([OpenAPI](../gen/openapi/source.openapi.yaml)) that plugins may also serve.

## Compatibility

The package is versioned (`v1`). Changes within it are backwards compatible only: fields and RPCs are added, never removed, renumbered or retyped. `make breaking` enforces this against `main`.
