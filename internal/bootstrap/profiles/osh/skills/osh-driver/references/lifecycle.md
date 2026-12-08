# Driver Lifecycle (osh-core v2.0.5)

Paths are relative to `sensorhub-core/src/main/java/org/sensorhub/` in osh-core v2.0.5.

## Class chain

`YourSensor extends AbstractSensorModule<YourConfig>` (`impl/sensor/AbstractSensorModule.java`), which extends
`AbstractModule<ConfigType>` (`impl/module/AbstractModule.java`). Fields you inherit and use: `config`,
`eventHandler`, `stateLock`, `uniqueID`, `xmlID`, `sensorDescription`, `sensorDescLock`.

## Wrappers and hooks

`init()`, `start()` and `stop()` are template methods in `AbstractModule`. Each calls a `before*` step, your `do*`
hook and an `after*` step. `AbstractSensorModule` puts real work in those steps:

| Step | What it does |
| --- | --- |
| `beforeInit()` | Runs `ConfigValidator` on the config, then clears `uniqueID`, `xmlID`, the SensorML description, all outputs and all control inputs |
| `afterInit()` | Sets a random `urn:uuid:` UID when your `doInit()` set none; adds location/orientation outputs when the config has a position |
| `beforeStart()` | Registers the driver with the hub's system registry and waits for the result |
| `afterStop()` | Unregisters the driver |

So override the `do*` hooks only. When you override a `before*` or `after*` step, call `super` first; without it
the driver never registers and the node shows no system and no datastreams.

## Module states

`ModuleState` (`api/module/ModuleEvent.java`): `LOADED`, `INITIALIZING`, `INITIALIZED`, `STARTING`, `STARTED`,
`STOPPING`, `STOPPED`. Two comparisons matter:

- `isInitialized()` compares ordinals, so `STARTED` and `STOPPED` both count as initialized.
- `isStarted()` is true only in `STARTED`.

How each wrapper moves the state:

| Call | Success | Your hook throws |
| --- | --- | --- |
| `init()` | `INITIALIZING` then `INITIALIZED` | Error stored, state back to `LOADED`, nothing rethrown |
| `start()` | `STARTING` then `STARTED` | Error stored, then `stop()` runs, state ends at `STOPPED`, nothing rethrown |
| `stop()` | `STOPPING` then `STOPPED` | Error stored, state stays at `STOPPING` |

`start()` throws only from its precondition: a module below `INITIALIZED` gets
`SensorHubException("Module must first be initialized")`. `stop()` does nothing in `LOADED`, `STOPPING` or
`STOPPED`, and runs your `doStop()` in every other state, including `INITIALIZED` after an `init()` that never saw a
`start()`.

The stored error is a `SensorHubException` whose message is the wrapper's text (`Cannot initialize module`,
`Cannot start module`) and whose cause is your exception; read `getCurrentError().getCause()` for your message.
`waitForState(state, timeout)` is the call that turns a stored error into an exception. It returns `false` on
timeout.

## doInit obligations

`ISensorModule` says inputs and outputs are created in init, even if they change later. In `doInit()`:

1. Check the config fields that the annotations do not check (see module-wiring.md). Throw a
   `SensorHubException` that names the field.
2. Call `generateUniqueID(UID_PREFIX, config.serialNumber)` and `generateXmlID(XML_PREFIX, config.serialNumber)`.
   `generateUniqueID` strips whitespace from the suffix. `generateXmlID` replaces characters outside
   `[a-zA-Z0-9_-]` with `_` and upper-cases the suffix.
3. Create each output, call `addOutput(output, false)` (`true` marks a status output), and build its structure.
4. Create each control, call `addControlInput(control)`, and build its command structure.

Why not later: `beforeStart()` registers what exists at that moment. `addOutput` and `addControlInput` register on
the spot only while the module is already `STARTED` and has a hub, and the output's structure must exist by then.

Do not open the device or start threads in `doInit()`. `init()` runs again on every re-init and config update, and
`beforeInit()` throws away the old outputs, so a thread started there keeps a reference to a dead output.

## doStart

Open the connection and start acquisition. Registration is already complete when `doStart()` runs, so data you
publish from here on reaches the hub. A sensor with no hub (a unit test) skips registration.

Write down what `doStart()` does when the device is unreachable, and test it. Two policies work:

- Throw a `SensorHubException` naming the address. The module ends at `STOPPED` with the error set. The user
  fixes the config and starts it again.
- Start, report `isConnected() == false`, and reconnect in the background with a bounded, stoppable loop.

Do not report `STARTED` with `isConnected() == true` while the device is unreachable.

## doStop

`doStop()` must undo `doStart()`, survive a `doStart()` that failed halfway, and never throw.

```java
@Override
protected void doStop() {
    running = false;
    if (reader != null) {
        reader.shutdownNow();
        reader = null;
    }
    if (link != null) {
        try {
            link.close();
        } catch (IOException e) {
            getLogger().warn("Error closing link to {}", config.host, e);
        }
        link = null;
    }
}
```

A `doStop()` that throws leaves the module in `STOPPING`. Every later `waitForState(STOPPED, ...)` then waits until
its timeout, and restarts through the registry or `RobustConnection.reconnect()` stall.

## Restart, re-init and config updates

- A restart is `stop()` then `start()`. It does not call `doInit()`: `canStart()` accepts `STOPPED`, and the
  registry's start path skips `init()` when `isInitialized()` is true. Outputs and controls keep their objects.
- A re-init is an explicit `init()`. `beforeInit()` clears outputs and controls, so `doInit()` must build them
  again. Code that held the old output objects must fetch the new ones.
- `updateConfig(newConfig)` in `AbstractModule` stops the module if it was started, sets the config, calls
  `init()`, and calls `start()` again if it was started. `AbstractSensorModule.updateConfig` also rebuilds the
  SensorML description and calls `notifyNewDescription(...)` when the config carries a `sensorML` value.

Design for both paths: `doStart()` must work after a `doStop()` without a `doInit()` in between.

## cleanup

`cleanup()` is empty by default and is not part of `stop()`. `ModuleRegistry.destroyModule` calls it when a user
deletes the module. Delete persistent files there, if the driver writes any.

## Auto start

`ModuleConfig.autoStart` defaults to `false`. A module added from the admin UI also gets `autoStart = false`
(`ModuleRegistry.createModuleConfig`). So a driver does not start by default; a `config.json` entry sets
`"autoStart": true` to start it at boot. Tests and docs must not assume it starts by itself.

At boot, `ModuleRegistry.loadAllModules` starts database modules first and waits for them, then starts every other
auto-start module on a thread pool. Order among drivers is not defined. When your driver needs another module,
wait for it with `getParentHub().getModuleRegistry().waitForModuleType(type, ModuleState.STARTED)`.

The auto-start path catches and logs `init()` and `start()` failures. A broken driver logs `Cannot initialize
module` or `Cannot start module` and the node keeps running.

## SensorML description

`getCurrentDescription()` builds the description on first use through `updateSensorDescription()`, under
`sensorDescLock`. The default implementation:

- reads a static SensorML document when `config.sensorML` is set (a value without `:` is loaded as a class-path
  resource next to the config class);
- fills, only where the document left them empty, the XML ID, the UID, `name` and `description` from the config,
  a valid time, the outputs, the control inputs as parameters, and the position from the config.

To add device facts, override it, keep the lock, call `super` first, and edit in place:

```java
@Override
protected void updateSensorDescription() {
    synchronized (sensorDescLock) {
        super.updateSensorDescription();
        var sml = new SMLHelper();
        sml.edit((PhysicalSystem) sensorDescription)
            .addIdentifier(sml.identifiers.serialNumber(config.serialNumber))
            .addIdentifier(sml.identifiers.modelNumber(deviceModel));
    }
}
```

When the description changes while the driver runs, call `notifyNewDescription(System.currentTimeMillis())`.
Without it `getLatestDescriptionUpdate()` does not move and consumers keep the old description.

## Connection state

`isConnected()` is yours to write. `ISensorDriver` asks it to detect the device for real, and allows it to block.
Return the transport state or the age of the last valid frame, not a constant. Call
`notifyConnectionStatus(connected, name)` on a change so the node logs and publishes it. See
connectivity-identity-logging.md for reconnect loops.

## Status and errors

- `reportStatus(msg)` sets a status line the admin UI shows; `clearStatus()` removes it.
- `reportError(msg, e)` stores the error, logs it and publishes an error event. It does not change the state.
  `reportError(msg, e, true)` logs at debug level, which suits an expected retry.
- `clearError()` removes the stored error. `canInit()` and `canStart()` clear it for you.
- `checkStarted()` throws `IllegalStateException` when the module is not `STARTED`; use it as a guard in methods a
  caller may reach early.
