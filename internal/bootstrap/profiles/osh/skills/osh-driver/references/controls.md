# Driver Controls (osh-core v2.0.5)

Paths are relative to `sensorhub-core/src/main/java/org/sensorhub/` in osh-core v2.0.5. Add a control only when a
spec scenario needs the device to take a command.

## The contract

`IStreamingControlInterface` (`api/command/IStreamingControlInterface.java`) defines the exchange:

- `getName()`: the control's name.
- `getCommandDescription()`: the command structure, built before registration and never `null`.
- `getCommandEncoding()`: defaults to a text encoding.
- `submitCommand(ICommandData)`: returns `CompletableFuture<ICommandStatus>`.
- `validateCommand`, `updateCommand`, `cancelCommand`: the last two default to failed futures.

The interface's Javadoc sets the status rules. A final code (`COMPLETED`, `REJECTED`, `FAILED`) in the returned
future ends the exchange. A non-final code (`ACCEPTED`, `SCHEDULED`, `EXECUTING`, `PENDING`) means later reports
follow on the control's event channel with the same command ID. Put processing errors in the status; complete the
future exceptionally only for an internal fault.

## The base class

`AbstractSensorControl<T>` (`impl/sensor/AbstractSensorControl.java`) gives you two ways in:

| Override | Use for | Result |
| --- | --- | --- |
| `execCommand(DataBlock params)` | A short synchronous command | `true` gives `COMPLETED`; `false` gives `FAILED` with no message; a `CommandException` gives `FAILED` with its message |
| `submitCommand(ICommandData cmd)` | A command that needs its ID, a progress report, scheduling or a result | You build every status |

When you override neither, the base `execCommand` throws `UnsupportedOperationException`. That is not a
`CommandException`, so the future completes exceptionally and the caller sees only
`Internal error processing command`.

The base `submitCommand` runs `execCommand` with `CompletableFuture.supplyAsync`, which uses the shared
`ForkJoinPool`. Long blocking device I/O there starves other users of that pool; give a slow control its own
executor.

## Building the command structure

Any `DataComponent` works: a record, one scalar, or a `DataChoice` when one control offers several exclusive
commands. Build it once, in a method the sensor's `doInit()` calls, and return that instance from
`getCommandDescription()`.

```java
static final String NAME = "probeSettings";

void init() {
    var swe = new SWEHelper();
    commandStruct = swe.createRecord()
        .name(NAME)
        .label("Probe Settings")
        .definition(SWEHelper.getPropertyUri("ProbeSettings"))
        .addField("sampleIntervalMs", swe.createCount()
            .definition(SWEHelper.getPropertyUri("SamplingInterval"))
            .label("Sample Interval (ms)")
            .addAllowedInterval(100, 60000))
        .addField("heater", swe.createCategory()
            .definition(SWEHelper.getPropertyUri("HeaterMode"))
            .label("Heater Mode")
            .addAllowedValues("off", "low", "high"))
        .build();
}
```

Allowed intervals and values become part of the schema clients read, and `validateData` checks them.

## Executing a command

```java
@Override
protected boolean execCommand(DataBlock params) throws CommandException {
    if (!parentSensor.isStarted())
        throw new CommandException("Driver is not started");

    DataRecord cmd = commandStruct.copy();       // never call setData on the shared structure
    cmd.setData(params);

    var errors = new ArrayList<ValidationException>();
    cmd.validateData(errors);                    // checks the allowed intervals and values
    if (!errors.isEmpty())
        throw new CommandException("Invalid probe settings: " + errors.get(0).getMessage());

    int intervalMs = cmd.getComponent("sampleIntervalMs").getData().getIntValue();
    String heater = cmd.getComponent("heater").getData().getStringValue();
    return parentSensor.applySettings(intervalMs, heater);
}
```

Rules:

- **Copy before `setData`.** The structure you return from `getCommandDescription()` is the registered schema.
  Writing data into it changes what every caller reads and races with the next command.
- **Validate yourself.** No code in osh-core v2.0.5 calls `validateCommand`. Check types, ranges, units and
  allowed values in `execCommand` or `submitCommand`. Reject an unknown command with a message that names it.
- **Choices.** For a `DataChoice`, copy it, call `setData`, and read `getSelectedItem()` and its name. Matching on
  the item name survives a reordering of the items; matching on its index does not.
- **Refuse after stop.** A command that arrives after `doStop()` must not reach the device.
- **No silent retry** of a command that is not idempotent. Report the failure.

## Status for long commands

Return a non-final status at once, then publish follow-ups on the control's own event handler:

```java
@Override
public CompletableFuture<ICommandStatus> submitCommand(ICommandData cmd) {
    return CompletableFuture.supplyAsync(() -> {
        // validate as above; on error:
        //   return CommandStatus.rejected(cmd.getID(), "heater must be off, low or high");
        worker.submit(() -> runCalibration(cmd));
        return CommandStatus.accepted(cmd.getID());
    }, commandExecutor);
}

private void runCalibration(ICommandData cmd) {
    // ... device work ...
    var done = CommandStatus.completed(cmd.getID());
    eventHandler.publish(new CommandStatusEvent(this, 100L, done));
}
```

`CommandStatus` (`api/command/CommandStatus.java`) has the factories `completed`, `rejected`, `failed`,
`pending`, `accepted`, `scheduled`, `progress`, and `completed` overloads that take an execution time and an
`ICommandResult` (`CommandResult.withData(...)` and others). Echo the command's ID in every status; that ID links
the follow-ups to the command.

A control that returns a result structure implements `IStreamingControlInterfaceWithResult`
(`getResultDescription()`, `getResultEncoding()`).

## Dispatch and failure modes

At registration (`impl/system/SystemDriverTransactionHandler.java`) the control becomes a command stream named by
`getName()`, and the hub subscribes the control's event handler to receive status events. The dispatcher:

- requests the next command only after the future of the current one completes, so one command at a time reaches
  a control. A blocking `execCommand` holds every later command for that control;
- turns an exceptionally completed future into `FAILED` with `Internal error processing command`, and logs the
  cause on the node;
- cancels its subscription when `submitCommand` itself throws instead of returning a future. After that the
  control receives no more commands until it is registered again. Catch everything inside `submitCommand`.

`AbstractControlInterface.isEnabled()` always returns `true`. Override it when the device can be offline, or reject
commands while it is.

## Naming

The name passed to `super(name, parentSensor)` is the key in `getCommandInputs()`, the command stream's input name,
and the SensorML parameter name (`updateSensorDescription()` adds each control as an updatable parameter). Use a
stable lowerCamelCase name. Two controls with one name leave only one in the map, without a warning. The command
stream's display name is `"<system name> - <structure label>"`.
