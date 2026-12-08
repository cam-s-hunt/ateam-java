# Encodings and format selection

Checked against `osh-core` tag `v2.0.5`, module `sensorhub-service-consys` and the SWE Common writers in
`lib-ogc/swe-common-core`.

## Format names

`ResourceFormat` defines these formats:

| Media type | Short name | Used for |
| --- | --- | --- |
| `application/json` | `json` | Plain JSON resources; on observations it selects om+json |
| `application/geo+json` | `geojson` | Systems, deployments, procedures, sampling features |
| `text/html` | `html` | Browser pages |
| `application/sml+json` | `sml3` | SensorML 3 JSON descriptions |
| `application/sml+xml` | `sml2` | SensorML 2 XML descriptions; the response header says `application/xml` |
| `application/om+json` | none | Observations with ids and times around each result |
| `application/swe+json` | none | SWE Common JSON records |
| `application/swe+csv` | none | SWE Common text records; `text/plain` and `text/csv` are aliases |
| `application/swe+xml` | none | SWE Common XML records; `text/xml` is an alias |
| `application/swe+binary` | none | SWE Common binary records |

`application/om+xml` has a constant but no observation writer. Asking for it answers `400 Unsupported format`.

## How the service picks a format

`BaseHandler.parseFormat` reads `f`, then `format`. It resolves a short name first, then treats the value as a
media type. When neither parameter is present, the format is `auto`:

- When `Accept` contains `text/html`, handlers that have an HTML page render it.
- Otherwise lists and most resources fall back to JSON or GeoJSON.
- `/datastreams/{id}/observations` falls back to `swe+binary` when the datastream's record encoding is binary,
  and to om+json otherwise.
- A browser `User-Agent` (Firefox, Chrome, Safari) on `/datastreams/{id}/observations` picks the first
  compatible custom format, when one is configured.
- A single-resource GET answers `Content-Type: auto`. Lists answer `application/json`.

Escape `+` in query strings: `f=application/swe%2Bcsv`. An unescaped `+` decodes to a space.

## Formats per resource

| Resource | Accepted `f=` values | HTML |
| --- | --- | --- |
| `/`, `/conformance` | `json` | `Accept: text/html` only; `f=html` is a `400` |
| `/collections` | `json`, `html` | Both ways |
| `/systems`, `/procedures` | `geojson` (default), `json`, `sml3`, `sml2`, `html` | Both ways |
| `/deployments` | `geojson` (default), `json`, `sml3`, `html` | Both ways |
| `/samplingFeatures`, `/features` | `geojson` (default), `json`, `html` | Both ways |
| `/systems/{id}/history` | `geojson`, `json` | `Accept: text/html` only |
| `/properties` | `json`, `html`, `text/turtle` | Both ways |
| `/datastreams`, `/controlstreams` | `json`, `html` | Both ways |
| `/datastreams/{id}/schema`, `/controlstreams/{id}/schema` | `json` | `Accept: text/html` only |
| `/datastreams/{id}/observations` | om+json (`json`), `swe+json`, `swe+csv`, `swe+xml`, `swe+binary`, custom | None |
| `/observations` (no datastream) | om+json only | None |
| `/controlstreams/{id}/commands` | `json`, SWE formats | None |
| `/controlstreams/{id}/commands/{cid}/status` | `json` | None |

A SWE format on `/observations` without a datastream in the path fails, because the writer needs one schema.
Use `/datastreams/{id}/observations` for every SWE format.

## Formats a datastream offers

`SWECommonUtils.getAvailableFormats` fills the `formats` list on each datastream:

1. `application/om+json`, always.
2. `application/swe+json`, `application/swe+csv` and `application/swe+xml`, unless the record encoding is binary
   and holds a `BinaryBlock` member (compressed video or images).
3. `application/swe+binary`, always.
4. Each custom format whose `isCompatible` returns `true` for this datastream.

For a datastream with a binary block, om+json writes the string `Compressed binary result not shown in JSON` in
place of the result. Only `swe+binary` and custom formats carry the data.

Treat the list as a claim. Probe each format a client needs and check the status and the full body.

## The datastream schema

`/datastreams/{id}/schema` takes `f=json` and a second parameter, `obsFormat`, which picks the schema form:

| `obsFormat` | Response fields |
| --- | --- |
| absent, `json` or `application/om%2Bjson` | `obsFormat`, `resultSchema` (time fields with a sampling, phenomenon, forecast or run time definition removed) |
| `application/swe%2Bjson`, `application/swe%2Bcsv`, `application/swe%2Bxml`, `application/swe%2Bbinary` | `obsFormat`, `recordSchema` (every field, time included), and `recordEncoding` except for JSON |
| `logical` | A JSON Schema of the record, with `x-ogc-definition` and `x-ogc-unit` |

Read `recordSchema` and `recordEncoding` before you parse CSV or binary. Field order is the only column map.

## One observation in each format

The example driver output is named `waterLevel` and labelled `Water Level`. Its record holds `time` (ISO 8601 UTC,
sampling time definition), `depth` (Quantity, `m`), `pumpOn` (Boolean) and `mode` (Category). The values are
illustrative.

om+json, `f=json`:

```json
{"items":[{"id":"<obs id>","datastream@id":"<ds id>",
  "phenomenonTime":"2026-03-02T10:15:00Z","resultTime":"2026-03-02T10:15:00Z",
  "result":{"depth":2.41,"pumpOn":true,"mode":"AUTO"}}]}
```

The envelope adds `foi@id` when the observation has a feature of interest, and `links` when another page exists.
The time field moves out of `result` into `phenomenonTime`.

swe+json, `f=application/swe%2Bjson`: a bare array, time kept as a field, no ids, no `links`.

```json
[{"time":"2026-03-02T10:15:00Z","depth":2.41,"pumpOn":true,"mode":"AUTO"}]
```

swe+csv, `f=application/swe%2Bcsv`: one line per record, no header row, fields in schema order.

```text
2026-03-02T10:15:00Z,2.41,true,AUTO
```

Default separators are `,` between fields and a newline between records. When the driver's own encoding is a text
encoding, the service keeps the driver's separators. Read `recordEncoding` before you split lines. Vectors and
nested records flatten into consecutive columns.

swe+xml, `f=application/swe%2Bxml`: a `records` element with one element per record, named after the output.

```xml
<records><waterLevel><time>2026-03-02T10:15:00Z</time><depth>2.41</depth><pumpOn>true</pumpOn><mode>AUTO</mode></waterLevel></records>
```

swe+binary, `f=application/swe%2Bbinary`: packed values with no delimiters. The layout follows `recordEncoding`
from the schema endpoint with `obsFormat=application/swe%2Bbinary`. Save it with `curl -o` and inspect it with `xxd`.

```bash
curl -s -o latest.bin "$OSH_API/datastreams/$DS/observations?f=application/swe%2Bbinary&resultTime=latest"
curl -s "$OSH_API/datastreams/$DS/schema?f=json&obsFormat=application/swe%2Bbinary" | jq .recordEncoding
```

## Gotchas

- SWE formats lose paging. Their collection writer emits no `links`, so there is no `next` link. Page by time
  window, or page with om+json.
- SWE formats carry no observation id, datastream id or feature of interest id. Use om+json when you need them.
- The response is streamed. When an encoder fails mid-way, the status line is already `200` and the body just
  stops. Check that JSON parses and that XML ends with `</records>`. Older releases truncated `swe+xml` and failed
  `swe+binary` on records holding a range component; this was not re-checked on `v2.0.5`.
- A browser sending `Accept: text/html` gets `text/plain` for `swe+csv` and `application/xml` for `swe+xml`, so
  the page displays.

## Custom formats

A custom format adds a media type for observations of compatible datastreams. Add an entry to the service config:

```json
"customFormats": [
  { "objClass": "org.sensorhub.impl.service.consys.CustomFormatConfig",
    "mimeType": "application/vnd.example.level+json",
    "className": "org.example.osh.LevelFormat" }
]
```

The class implements `org.sensorhub.impl.service.consys.obs.CustomObsFormat`: `isCompatible(dsInfo)`,
`getSchemaBinding(...)` and `getObsBinding(...)`. It needs a public no-argument constructor, and the module
registry must find the class (`osh-driver` covers packaging). A class that fails to load logs
`Error while initializing custom format for <type>`; the service still starts without that format.

Custom formats apply only under `/datastreams/{id}/observations`, where the datastream is known.
