---
name: osh-driver
description: >-
  Write, extend or review an OpenSensorHub sensor driver module against osh-core v2.0.5: lifecycle, outputs,
  controls, config and discovery, OSGi packaging, hardware-free tests and the driver's OpenSpec capabilities.
  Use it when you create or port a driver, add an output or control, or debug a driver that does not appear,
  does not start or does not publish.
---

# Write an OpenSensorHub Driver

A driver is one Gradle module that the node loads as a sensor module. This skill covers the module itself. The
`osh-node` skill covers the pin, wiring the module into a node, running the node and its smoke test. The
`osh-consys` skill covers the Connected Systems API and proving outputs end to end.

The profile pins `osh-core` to tag `v2.0.5` (Java 17, Gradle 8.10.2, JUnit 4.13) and keeps the official node
template's OSGi packaging. Every class, method and behaviour named here was read in that tag's source. When a
statement in this skill and the pinned source differ, the source wins; record the difference in your handoff.
Optional docs: Context7 libraries `/opensensorhub/osh-core` and `/websites/opensensorhub`. They describe several
versions, so check each API they show against the v2.0.5 source before you use it.

Deep dives, one per subject. Read the one your task touches:

- [references/lifecycle.md](references/lifecycle.md): hooks and wrappers, module states, `doInit`, start, stop, re-init.
- [references/outputs.md](references/outputs.md): record structure, publishing, data blocks, threading, video.
- [references/controls.md](references/controls.md): command structure, execution, status reports, naming.
- [references/module-wiring.md](references/module-wiring.md): Config, Descriptor, discovery, `config.json`, admin UI.
- [references/osgi-and-dependencies.md](references/osgi-and-dependencies.md): bnd task, dependency choice, natives.
- [references/connectivity-identity-logging.md](references/connectivity-identity-logging.md): reconnects, UID, SensorML, logs, secrets.
- [references/testing.md](references/testing.md): JUnit 4 tests without hardware, with `// spec:` citations.
- [references/spec-and-review.md](references/spec-and-review.md): OpenSpec layout, conformance checklist, README.

## 1. Pin the Version and Keep OSGi Packaging

Read `oshCoreVersion` and the `include/osh-core` submodule commit in the node build. If either is not v2.0.5, stop
and use the `osh-node` skill to pin it first; API names below are not checked against other versions.

This profile keeps the template's OSGi packaging: an `Activator`, an `osgi {}` block in `build.gradle`, and the
`META-INF/services` file. The node template launches a flat classpath (`java -cp "lib/*"`), and the same module
also builds an OSGi bundle (`*-bundle.jar`) that a Felix launcher can load. Keeping both costs one empty class and
four lines of Gradle.

If you drop OSGi, the Java code does not change. You delete the `Activator` and the `osgi {}` block, which also
removes `Bundle-Vendor`. In a build that does not apply osh-core's `common.gradle`, you also lose the bundle jar, the
`embedded*` configurations and the copied `Bundle-Name`, `Bundle-Description` and `Bundle-Version` attributes; write
those into the jar manifest yourself, or the admin UI shows placeholder text. The `META-INF/services` file stays in
both modes. Details: [osgi-and-dependencies.md](references/osgi-and-dependencies.md).

## 2. Specify the Driver Before You Code It

Write the driver's behaviour as OpenSpec requirements in ateam's format before the first class. Use flat capability
names so `// spec: <capability> / <requirement title>` resolves: `<driver>-module`, `<driver>-connectivity`,
`<driver>-output-<name>`, `<driver>-control-<name>`, `<driver>-metadata` and `<driver>-node-verification`. Create
only the capabilities that apply. Each requirement gets at least one error or boundary scenario with concrete
values. The layout, a scenario quality bar and an example are in
[spec-and-review.md](references/spec-and-review.md).

Decide and write down, in `design.md` when the change takes the design track: the UID prefix, each output's field
table (name, definition URI, unit, type), the connection policy when the device is down at start, and the thread
model.

## 3. Lay Out the Seven Pieces

Copy the template module `sensors/sensorhub-driver-template` to `sensors/sensorhub-driver-<driver>` and rename its
package and classes. A minimal driver has seven pieces:

| Piece | Template file | Job |
| --- | --- | --- |
| Config | `Config.java` | Extends `SensorConfig`; public fields become the admin UI form |
| Sensor module | `Sensor.java` | Extends `AbstractSensorModule<Config>`; owns lifecycle and identity |
| Output | `Output.java` | Extends `AbstractSensorOutput<Sensor>`; one record structure, one encoding |
| Descriptor | `Descriptor.java` | Extends `JarModuleProvider`; names the module and config classes |
| Service file | `META-INF/services/org.sensorhub.api.module.IModuleProvider` | Lists the Descriptor's full class name |
| `build.gradle` | `build.gradle` | `description`, `ext.details`, `version`, `osgi {}` block, dependencies |
| `config.json` entry | (node side) | `objClass`, `moduleClass`, `id`, `name`, `autoStart`, driver fields |

Plus `Activator.java` for OSGi and a module `README.md`. Update the package in all four places it appears: the
Java files, the tests, `Bundle-Activator` and the service file. Wiring rules:
[module-wiring.md](references/module-wiring.md).

## 4. Implement the Lifecycle Hooks

Override `doInit()`, `doStart()` and `doStop()`. Never override `init()`, `start()` or `stop()`; they run the
`before*`/`after*` steps that register the driver with the hub.

| Hook | Do | Do not |
| --- | --- | --- |
| `doInit()` | Check config, call `generateUniqueID` and `generateXmlID`, create each output and control, add it, build its structure | Open the device, start threads, publish |
| `doStart()` | Open the connection, start the reader thread or executor | Throw for a recoverable outage without a written policy |
| `doStop()` | Stop threads, close the connection, null what you null-check | Throw; assume `doStart()` ran to the end |
| `isConnected()` | Report the real transport state | Return a constant |

`init()` and `start()` catch your exception, report it and do not rethrow it. Read `getCurrentState()` and
`getCurrentError()` after each call. A new module has `autoStart = false`, so it does not start until someone
starts it. Full detail: [lifecycle.md](references/lifecycle.md).

## 5. Build Each Output

Build the record with `SWEHelper` or `GeoPosHelper` builders. Put a time field first with `asSamplingTimeIsoUTC()`;
the node finds the observation time by that definition URI, not by the field name. Give every field a
`definition`, a `label` and, for a `Quantity`, a UCUM unit. To publish: get a block, fill every field, set
`latestRecord` and `latestRecordTime` (milliseconds), then call
`eventHandler.publish(new DataEvent(time, this, block))`. The time field holds seconds as a `double`. The output
name becomes the datastream's `outputName`. Full detail: [outputs.md](references/outputs.md).

## 6. Add Controls Only When the Device Takes Commands

Extend `AbstractSensorControl<Sensor>`, build the command structure in the control's init method, and register it
with `addControlInput(control)` in `doInit()` (one argument in v2.0.5). Override `execCommand(DataBlock)` for a quick
synchronous command, or `submitCommand(ICommandData)` for one that reports progress. Copy the command structure
before `setData`, and validate parameters yourself: nothing in v2.0.5 calls `validateCommand`. Full detail:
[controls.md](references/controls.md).

## 7. Handle Connectivity, Identity, Logging and Secrets

Derive the UID from a constant prefix and a device serial taken from config, so it is stable across restarts and
distinct per instance. Use `RobustConnection` or your own bounded retry loop that stops in `doStop()`. Log through
`getLogger()` with `{}` placeholders. Keep passwords out of logs, exceptions and committed config; `config.json`
strings can read `${env;NAME}`. Full detail:
[connectivity-identity-logging.md](references/connectivity-identity-logging.md).

## 8. Test Without Hardware

Write JUnit 4 tests in the driver's package. Cover init, start, stop and restart, the record schema, and one
published record awaited on a `CountDownLatch`. Put the device behind a small interface so a test can supply a
fake. Each `@Test` carries a `// spec: <capability> / <requirement title>` line that `ateam test-spec` checks.
Patterns: [testing.md](references/testing.md).

## 9. Build and Record Evidence

Run the module build and record the command, its exit status and the commit:

```bash
./gradlew :sensorhub-driver-<driver>:build
```

Record the exit status of that command itself. Do not pipe it through `| tail` or another filter: the pipeline then
reports the filter's status, and a failed build reads as passing. Then run `ateam test-spec` and
`ateam state spec-check`. Node wiring, the run and the smoke test belong to the `osh-node` skill; proving each
output through the API belongs to the `osh-consys` skill. A unit build alone does not prove the driver loads.

In a node cloned from the template, remove or replace `sensors/sensorhub-driver-template` (and its lines in the root
`build.gradle` and `tools/sensorhub-test`): its tests cite no spec, so `ateam test-spec` fails on them.

## 10. Review Against the Checklist

Before handoff, walk the automated checks, judgment items and red flags in
[spec-and-review.md](references/spec-and-review.md). Each item names the ateam reviewer-bar category it falls
under, so a reviewer blocks only on a regression, silent corruption, a shown spec violation, a never-cut breach or
missing verification, and lists the rest as non-blocking.

## 11. Check the Gotchas

1. Driver missing from the add-module list: no service file, a wrong class name in it, or a Descriptor that does
   not override both `getModuleClass()` and `getModuleConfigClass()`. A `null` from either throws inside discovery
   and hides every module type, not only yours.
2. `doInit()` failed but nothing threw: the module is back in `LOADED`; read `getCurrentError()` or the log.
3. `doStop()` ran on half-built fields: a failed `doStart()` calls `stop()`, and so does `stop()` after `init()`
   without `start()`. Null-check everything.
4. Module stuck in `STOPPING`: `doStop()` threw. Catch and log inside it.
5. Observations dated 1970 or far in the future: the time field got milliseconds, or `latestRecordTime` got seconds.
6. Observations stamped with arrival time: the time field lacks the sampling-time definition.
7. Output or control silently replaced: two of them share a name; the maps are keyed by name.
8. Fields that keep old values: `renew()` returns a zero-filled block, and `copy()` shares the backing array with
   the source. Fill every field each time.
9. `NaN` sampling period: the template's histogram averages an empty list before the second sample. Return the
   configured period instead.
10. A second datastream after an upgrade: the record structure changed on a node that already holds observations.
    This is expected, so treat output names and structures as a public contract.
11. Command stream stops accepting commands: `submitCommand` threw instead of returning a failed future.
12. `getParentHub()` throws in a unit test: a test sensor has no hub. Keep hub calls out of the code a test runs,
    or guard them with `hasParentHub()`.
13. `RobustConnectionConfig.reconnectAttempts` below zero does not retry forever in v2.0.5; it stops after the first
    failure. See [connectivity-identity-logging.md](references/connectivity-identity-logging.md).

End with the Ponytail lines: what you skipped or did not check, and the residual risk.
