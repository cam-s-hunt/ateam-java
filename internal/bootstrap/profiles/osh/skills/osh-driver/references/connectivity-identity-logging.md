# Connectivity, Identity, Metadata, Logging and Secrets (osh-core v2.0.5)

Paths are relative to `sensorhub-core/src/main/java/org/sensorhub/`.

## Split the driver so each part is testable

Keep four concerns in separate classes, each small:

| Class | Job | Tested with |
| --- | --- | --- |
| Link | Opens, reads, writes and closes the transport | A fake in tests; the real device by hand |
| Parser | Turns bytes or frames into values; rejects bad input | Plain unit tests with byte arrays |
| Output | Builds the record structure and publishes | Schema and publish tests |
| Sensor module | Lifecycle, identity, wiring | Lifecycle tests with a fake link |

A trivial driver may fold the parser into the link. Do not put storage, a web service or data processing in a
driver; those are separate module types.

## Connections

Options, in the order to try them:

1. **A comm provider** (`api/comm/ICommProvider.java`): a module that gives you an `InputStream` and an
   `OutputStream`, chosen at run time from `CommProviderConfig<?> commSettings`. Load it in `doStart()` with
   `getParentHub().getModuleRegistry().loadSubModule(config.commSettings, true)`, start it, and stop it and set
   the field to `null` in `doStop()`. Once loaded this way, the driver owns its lifecycle. osh-core v2.0.5 ships
   TCP and UDP providers; serial providers come from add-on modules.
2. **`RobustConnection`** (`impl/module/RobustConnection.java`) around your own connect code. Implement
   `tryConnect()`, which returns `false` for a failed attempt and throws `IOException` to stop retrying.
   `waitForConnection()` blocks, reports `Attempting to connect to ... (n/m)` as status, and waits
   `reconnectPeriod` between attempts. `cancel()` stops the loop; call it from `doStop()`. `reconnect()` stops and
   starts the whole module on a new thread.
3. **A direct client** (HTTP, MQTT, a vendor SDK) when neither fits. Set connect and read timeouts, and write down
   why in `design.md`.

`RobustConnectionConfig` holds `connectTimeout` (3000 ms), `reconnectPeriod` (10000 ms) and `reconnectAttempts`
(0). Two traps in v2.0.5:

- With `reconnectAttempts == 0`, a `tryConnect()` that returns `false` makes `waitForConnection()` read
  `module.getCurrentError().getMessage()`. If you did not call `reportError` before returning `false`, that is a
  `NullPointerException`. Report the error first.
- The field's description says a negative value means no limit, but the loop stops when
  `numAttempts > reconnectAttempts`, which is true after the first failure for any negative value. Use a positive
  count, or your own loop, for long outages.

`waitForConnection()` runs inside `doStart()` and holds `stateLock`, so a long retry window delays the module and
other callers that wait on its state. For a device that may be down for minutes, start, report disconnected, and
reconnect on your own executor.

Rules for any reconnect loop:

- Bound it, or document that it is unbounded, and honour the configured timeouts and period.
- Wait between attempts (a fixed period or backoff); never spin.
- Run one attempt at a time. Close the failed socket or stream before the next attempt.
- Stop promptly on `doStop()`: check a `volatile` flag, interrupt the thread or shut down the executor.
- Restore the interrupt flag when you catch `InterruptedException`, and leave the loop.
- On success call `clearError()` and `notifyConnectionStatus(true, name)`; on loss,
  `notifyConnectionStatus(false, name)` and make `isConnected()` return `false`.

## Untrusted input

Network payloads, serial frames and config strings come from outside the trust boundary. The parser checks length,
framing, checksum, value ranges and character encoding before anything is published, and bounds every buffer and
queue. A malformed frame is logged at debug level, counted, and dropped; it must not stop the reader thread or reach
the output as zeros. When a measurement is missing, either publish nothing or model the gap in the schema (a NIL
value); do not publish an invented zero. Never build a URL or a shell command from command parameters or config
values without checking them first.

## Identity

The system UID is a URN that is stable across restarts and unique on the node:

```java
static final String UID_PREFIX = "urn:osh:sensor:thermo:";
static final String XML_PREFIX = "THERMO_";

generateUniqueID(UID_PREFIX, config.serialNumber);   // urn:osh:sensor:thermo:probe-001
generateXmlID(XML_PREFIX, config.serialNumber);      // THERMO_PROBE-001
```

The template uses the same shape with `urn:osh:template_driver:`. Take the suffix from a device serial or another
identifier the user configures. When `doInit()` sets no UID, `afterInit()` makes a random `urn:uuid:` one and
`saveState`/`loadState` keep it across restarts; that UID tells a user nothing about the device, so set your own.
When the suffix is `null`, `generateUniqueID` uses the first eight characters of the module `id`.

The module `id` in `config.json` is a different thing: the node's local key for the module, used for its state and
log folder. The UID is what clients and other systems see. Output names and control names, together with the UID,
form the public contract.

## Metadata

The SensorML description should identify the physical device: name, description, at least one identifier (serial
number, model, manufacturer), and the position when it is fixed. Take every value from the device or the config;
do not invent one. Add identifiers in `updateSensorDescription()` as shown in lifecycle.md, using
`SMLHelper.identifiers` (`serialNumber`, `modelNumber`, `manufacturer`, `shortName`, `longName`). Call
`notifyNewDescription(...)` when the description changes at run time. `config.lastUpdated` sets the description's
valid-time start; change it only when the description really changed.

To check that the description serializes, write it with `new SMLUtils(SMLUtils.V2_0).writeProcess(out, desc, true)`
and read it back with `readProcess(...)`; `SMLJsonBindings` has `writeDescribedObject` and `readDescribedObject`
for JSON.

## Logging

- Use `getLogger()` from `doInit()` on. It is the per-module logger that `ModuleUtils.createModuleLogger` builds
  from the module `id`, so lines land in that module's log. Called before the config is set (from a constructor),
  it returns a plain class logger and `AbstractModule` keeps that one for the module's life, so never call it from
  a constructor. The template's static `LoggerFactory` logger also bypasses the per-module log.
- Use `{}` placeholders. `debug` for diagnostics and per-frame events, `info` for lifecycle, `warn` and `error` for
  faults with the exception as the last argument so the stack trace is kept.
- No `System.out` and no `printStackTrace`.
- `reportStatus(msg)` also logs at `info`, so do not call it per sample.

## Errors

- Lifecycle hooks throw `SensorHubException` (or `SensorException`) with a message that names the field, address
  or step that failed.
- `reportError(msg, e, true)` for an expected, retried failure; `reportError(msg, e)` for a fault. Neither changes
  the module state.
- Do not catch `Exception` or `Throwable` and continue silently. A reader loop may catch per frame, log, and go on,
  but it must not hide a dead link.

## Secrets

- No password, token or key in source, tests, sample config or the README.
- In `config.json`, read secrets with `${env;NAME}` or `${file;/path}`. Mark the config field
  `FieldType.Type.PASSWORD` so the admin form masks it. The node still saves the expanded value if someone saves the
  config from the UI; tell users in the README.
- Never log a secret, an authorization header or a raw payload that may hold one, and keep secrets out of exception
  messages.
- A node with the default admin credentials is a throwaway test node only; node security is the `osh-node`
  skill's subject.
