# Hosting source plugins

A host (the Panelarr server, or any program) talks to plugins through [`sdk/client`](../sdk/client/client.go). Every way of reaching a plugin gives the same `client.Client`:

| Constructor | For |
|---|---|
| `client.Managed(path, opts)` | a plugin binary the host starts itself (go-plugin, gRPC on a local socket); `Close` stops it |
| `client.Remote(url, client.RemoteOptions{APIKey: key})` | a plugin running as a service, in any language; speaks gRPC (`Connect: true` for the Connect protocol) |
| `client.GRPC(conn)` | a gRPC connection the host dialled itself |
| `client.InProcess(p)` | a plugin in the same process, for tests |

## Lifecycle

1. `GetInfo`: identity, capabilities, limits, `config_schema` and the common services it can use.
2. `Health`: take the `instance_id` and [name it](#restarts-and-instances) on the calls that follow.
3. `SetConfig` with the configuration the admin entered (render `config_schema` as a form). Call it again whenever it changes.
4. `ListSources` (again whenever `DYNAMIC_SOURCES` is declared), then `SetNetworkProfile` per source for plugins that declare the network profile common service.
5. For plugins with `PACKAGES`: list, install, update, reload and remove packages, set each one's languages, and show their origins (`ListOrigins`, `RefreshOrigin`) and installed details. For plugins with `HEALTH_CHECKS`: show `Source.health` and offer `SetSourceHealthCheck` as a per-source switch. Install and update can take minutes; they're idempotent, so retrying is safe. Re-list sources after a change (`Source.package_id` says which package each comes from).
   When importing another app's data, find its sources by `Source.compat_ids` (`"<scheme>:<id>"`), and suggest packages whose `PackageSource.compat_ids` have the missing ones. Several sources can claim one ID: pick by your own rules (say, one the user may use, then the earliest-added plugin).
6. For plugins with `JOBS`: show their jobs next to your own, start them with `RunJob` (pass `on_behalf_of` with your user, so the plugin's history names them) and follow the run with `GetJobRun`. `ALREADY_RUNNING` errors carry the running run's ID. Show a job's `disabled_reason` and don't offer "Run now" while it's set (a start would answer `JOB_DISABLED`).
7. Browse, search and fetch. `GetNetworkProfile(source)` shows which profile a source really uses (pushed, the plugin's own, or none). Respect `limits` and `RATE_LIMITED` retry hints: `default_rate_limit` and `max_concurrency_per_source` pace the API calls; `image_rate_limit` and `max_image_concurrency_per_source` pace `FetchImage` alone. No image rate limit means the plugin paces images itself, so don't add your own. That never means unthrottled when you push a network profile with a rate limit: the plugin applies the profile's limit to all of the source's requests, images included.

## Restarts and instances

A plugin keeps what a host sent it (configuration, network profiles) in memory, unless it stores it itself. A host can tell that a plugin was restarted and set it up again:

1. Take `instance_id` from `Health`. An empty one comes from a plugin that predates it: there is nothing to name.
2. Set the plugin up in the order of the [lifecycle](#lifecycle) (configuration, sources, network profiles), then make normal calls, naming the ID on all of them: `client.ExpectInstance(ctx, id)` does that with every client of this package. A host without it sends the header `panelarr-expect-instance: <id>` (gRPC metadata).
3. A plugin that is no longer that instance refuses the call before doing anything: `plugin.IsInstanceChanged(err)`, on the wire `FAILED_PRECONDITION` with the reason `INSTANCE_CHANGED`. For `FetchImage` the refusal comes from the stream, instead of its first message.
4. Ask `Health` again, set the plugin up again (one setup at a time per plugin) and repeat the call once: the refused one did nothing.

Name the instance on requests to a plugin's own HTTP routes too, such as a relative `icon_url`: set the header `plugin.ExpectInstanceHeader`. `plugin.InstanceChangedResponse(res)` recognises the refusal there (status `412`).

Keep watching `Health().instance_id` as well: a changed value means the same, set the plugin up again.

Only the ID given last is accepted. A plugin that forwards to a backend reports an ID that also changes when the backend restarts; once a `Health` answer has carried the new one, the old one is refused.

Run **one plugin process per address**: several copies behind one address each have their own ID and their own configuration and profiles, which isn't supported.

Plugins built before the header existed ignore it and run the call. The [conformance suite](conformance.md) reports a plugin that gives an ID but doesn't check it.

## Errors

Errors come back as `*plugin.Error` with the gRPC code, the source error reason (`plugin.ErrorReason(err)`: `SOURCE_DOWN`, `RATE_LIMITED`, `CLOUDFLARE_CHALLENGE`, `NOT_FOUND`, `LOGIN_REQUIRED`, `UNSUPPORTED`, or `INSTANCE_CHANGED`, [above](#restarts-and-instances)) and any retry hint.

For a remote plugin, the error keeps the Connect error it came from as its cause, which tells an error the plugin answered with apart from a failure to talk to it:

```go
var ce *connect.Error
switch {
case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
	// Your own cancellation or timeout, returned unconverted. Check it first:
	// it can also match the next case.
case errors.As(err, &ce) && !connect.IsWireError(err):
	// No answer to go by: the plugin is down or unreachable, the connection
	// broke, or the response couldn't be read.
}
```

Managed and in-process plugins don't use Connect, so their errors have no such cause: check `errors.As` too, as above, and don't rely on `connect.IsWireError` alone. A call cancelled or timed out on your side is not converted: match it with `errors.Is(err, context.Canceled)` or `context.DeadlineExceeded`.

## A fixture for host tests

[`plugintest.New()`](../sdk/plugintest/fake.go) is a made-up plugin with two sources, series, chapters, pages and images, and packages: the two sources' packages (one with an update) and a multi-language package to install. Its origins are `store-a` and `store-b`; `fake.BreakOrigin(id, true)` makes refreshing one fail, and `fake.DisableJob(id, reason)` disables a job. Every source has the compat ID `example-app:<source id>`. It has two jobs: `refresh` finishes at once, and `hold` runs until it's cancelled or `fake.Release()` is called. Set `fake.Langs` for the plugin-level languages, `fake.Packages = nil` for a plugin without packages, or `fake.Jobs = nil` for a plugin without jobs. Serve it with `client.InProcess`, or with `plugin.NewHandler(fake, key)` on an `httptest` server for a remote plugin. Set `fake.Config` to test the configuration flow, and read `fake.Profile(id)` and `fake.Calls()` to check what the host sent.

## Images

`client.ReadImage(ctx, c, req, maxBytes)` reads a whole image; `FetchImage` streams it.
