# Resources, query parameters and errors

Checked against `osh-core` tag `v2.0.5`, module `sensorhub-service-consys`. Paths hang off `$OSH_API`
(`/sensorhub/api` on the node template).

## Service config keys

Keys that `ConSysApiService` reads in `v2.0.5`. The config class also declares `enableTransactional`,
`maxResponseLimit`, `virtualSystemGroup` and `defaultLiveTimeout`, but no `v2.0.5` code reads them.

| Key | Default | Effect |
| --- | --- | --- |
| `endPoint` | `/api` | Path under the HTTP server's `servletsRootUrl`, so `/sensorhub/api` |
| `databaseID` | none | Module id of the database that receives writes made through this API |
| `exposedResources` | none | Filtered view that limits what the API shows |
| `customFormats` | `[]` | `{mimeType, className}` pairs for extra observation encoders |
| `security.requireAuth` | `true` | HTTP authentication on every path; the template sets `false` |
| `security.enableAccessControl` | `false` | Per-resource permissions from the security realm |
| `uriPrefixMap` | `[]` | `"prefix uri"` pairs for CURIE expansion; a malformed entry stops the service |
| `threadPoolSize` | `0` | `0` or less means one thread per CPU |

## Resource tree

`ConSysApiService.doStart` mounts the handlers. Indentation shows nesting. `a | b` means two names for one handler.

```text
/                                   landing page (JSON or HTML)
/conformance                        conformance class URIs
/collections                        all_systems, all_datastreams, all_fois, all_procedures
/static                             files for the HTML pages
/features                           only when the read database has a feature store
/procedures                         only when the read database has a procedure store
/properties                         only when the read database has a property store
/systems
    /subsystems | members           nests to any depth
    /history                        earlier versions of the description
    /samplingFeatures | fois
    /datastreams                    includes the datastreams of subsystems
    /controlstreams
    /events                         WebSocket only
/deployments                        only when the read database has a deployment store
    /subdeployments | members
/samplingFeatures | fois
    /history
    /observations
/datastreams
    /schema
    /observations
    /stats
    /events                         WebSocket only
/observations
/controlstreams
    /schema
    /commands
        /status
        /result
    /status
    /events                         WebSocket only
```

Each collection also answers `{collection}/count` with `{"count":N}`. The count uses the same filters as the list.

A nested path checks the parent id first. An unknown parent id answers `404 Resource not found: <id>`. An unknown
segment name answers `400 Invalid resource name: '<name>'`.

## Query parameters

Lists on every collection:

| Parameter | Meaning |
| --- | --- |
| `limit` | Page size. Default `100`. Values above `10000` become `10000`. |
| `offset` | Items to skip. The `next` and `prev` links in `links` carry it for you. |
| `id` | Comma-separated resource ids, or comma-separated UIDs on feature resources. Do not mix the two kinds. |
| `q` | Keywords. |
| `f`, `format` | Response format. See [encodings.md](encodings.md). |

A parameter that takes one value answers `400 Parameter '<name>' must have a single value` when given two.

Systems, procedures, deployments, sampling features:

| Parameter | Meaning |
| --- | --- |
| `uid` | Unique ids (URNs). |
| `validTime` | Description valid at a time or over an interval. |
| `bbox`, `geom` | Spatial filter: four numbers, or WKT. |
| `featureType` | Feature type filter. |
| `parent` | Systems: ids or UIDs of the parent system. |
| `searchMembers` | Systems: `true` also searches subsystems. Without it, the list shows top-level systems only. |
| `foi`, `procedure` | Systems: filter by sampling feature or procedure. |

Datastreams and control streams:

| Parameter | Meaning |
| --- | --- |
| `system` | System ids or UIDs. Includes subsystem members. |
| `foi` | Datastreams: sampling feature ids. |
| `observedProperty` | Datastreams: property definition URIs. |
| `validTime` | Datastreams: version filter. Absent means every version, old ones included. |

Observations:

| Parameter | Meaning |
| --- | --- |
| `phenomenonTime`, `resultTime` | Instant, interval, `latest`, or `latest/..` for streams. |
| `order` | `desc` or `descending` reverses the time order. |
| `dataStream` | Datastream ids. The capital `S` matters. |
| `system`, `foi` | System or sampling feature ids or UIDs. |
| `observedProperty` | Property definition URIs. |
| `bbox`, `location` | Spatial filter on the observation location: four numbers, or WKT. |
| `replaySpeed` | Streams of a past interval only: playback rate, default `1.0`. |

Commands and status:

| Parameter | Meaning |
| --- | --- |
| `issueTime` | Command issue time; `order=desc` reverses it. |
| `statusCode` | Latest status code: `PENDING`, `ACCEPTED`, `REJECTED`, `SCHEDULED`, `UPDATED`, `CANCELED`, `EXECUTING`, `FAILED`, `COMPLETED`. An unknown code is a `400`. |
| `executionTime` | Execution time of the status report. |

Time syntax comes from `TimeExtent.parse`: `2026-03-02T10:00:00Z`, `2026-03-02` (midnight),
`2026-03-02T10:00:00Z/2026-03-02T11:00:00Z`, `../2026-03-02T11:00:00Z`, `2026-03-02T10:00:00Z/..`, `now`,
`now/..`, `../now`.

## JSON shapes worth knowing

A datastream (`/datastreams/{id}?f=json`) carries `id`, `name`, `system@id`, `outputName`, `validTime`,
`phenomenonTime`, `resultTime`, `observedProperties`, `resultType` and `formats`.

A command (`/controlstreams/{id}/commands?f=json`) carries `id`, `controlstream@id`, `issueTime`, `sender`,
`currentStatus` and `parameters`.

A status report carries `id`, `command@id`, `reportTime`, `statusCode`, and when present `percentCompletion`,
`executionTime`, `message` and `results`.

`/controlstreams/{id}/schema?f=json` returns `commandFormat` and `parametersSchema`, plus `resultSchema` when the
command returns a result.

## Write behaviour

| Request | Success | Notes |
| --- | --- | --- |
| POST one resource to a collection | `201` and `Location` | Empty body. |
| POST several resources (a JSON array) | `201` | Body is a JSON array of resource paths. |
| POST a system with an existing `uniqueId` | `201` | Returns the existing system. |
| POST an observation (om+json) | `201` and `Location` | Fields: `phenomenonTime`, `resultTime`, `foi@id`, `result`. |
| POST a command | `200` or `201` | Body is the status report. See the SKILL, step 6. |
| PUT | `204` | Replaces one resource. PUT never creates. |
| DELETE | `204` | `cascade=true` on a system also deletes nested resources. |

`Content-Type` selects the parser. `application/json`, `application/geo+json`, `application/sml+json` and the
observation media types are accepted where the resource supports them. A missing header answers
`400 Missing content type`.

## Error messages

| Status | Message (exact prefix) | Cause |
| --- | --- | --- |
| `400` | `Unsupported format: <type>` | `f=` value or `Content-Type` the resource does not support |
| `400` | `Invalid time parameter: <value>` | Bad time syntax |
| `400` | `Invalid resource ID: <id>` | Id that does not decode |
| `400` | `The ID list cannot mix unique IDs (URIs) and local IDs` | Mixed `id` list |
| `400` | `Invalid resource name: '<name>'` | Unknown or unmounted path segment |
| `400` | `Invalid payload: ...`, `Invalid JSON: ...`, `Missing property: <name>` | Body does not parse |
| `400` | `No data provided` | Empty body |
| `400` | `Ingest Error: ...`, `Cannot update '<id>': ...`, `Cannot delete '<id>': ...` | Store rejected the write |
| `400` | `Resource is not writable` | Target stream has no write handler in the write database |
| `400` | `Only streaming requests supported on this resource` | Plain GET on `/events` |
| `400` | `Streaming is only supported on a specific datastream` | WebSocket on `/observations` |
| `401` | Authentication challenge | Anonymous user, permission needed |
| `403` | `Permission denied` | Signed-in user without the permission |
| `404` | `Resource not found` or `Resource not found: <id>` | Unknown id |
| `405` | `API is configured as read-only` | Write database is read-only |
| `405` | `Can only POST on collections`, `Can only PUT on specific resource`, `Can only DELETE a specific resource` | Wrong path level |
| `405` | `Observations can only be created within a Datastream` | POST to `/observations` |
| `405` | `Datastreams can only be created within a System resource` | POST to `/datastreams` |
| `202` | `Command accepted but request timed out ...` | Driver did not acknowledge in time |
| `500` | `Command rejected: <message>` | Driver rejected the command at once |
| `500` | `Internal server error` | Unexpected exception; the node log has the stack trace |

The body is JSON only when `Accept` is absent or contains `json`. Otherwise Jetty writes an HTML page with the
same status and message.
