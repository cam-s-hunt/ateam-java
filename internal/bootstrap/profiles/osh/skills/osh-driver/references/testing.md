# Testing a Driver Without Hardware (JUnit 4.13, osh-core v2.0.5)

Tests live in `src/test/java/` under the driver's own package, so they can reach package-private fields and
protected methods. They run in `./gradlew :sensorhub-driver-<driver>:build` and need no device and no node.

## Rules

- Every `@Test` carries a `// spec: <capability> / <requirement title>` line directly above it (annotations and
  Javadoc may sit between). `ateam test-spec` checks that the requirement exists. Cite more than one requirement
  with more than one line. The citation proves the reference exists, not that the assertions prove the
  requirement; a reviewer checks that.
- Tests are deterministic. Wait for events with a `CountDownLatch` and a timeout, never with a bare `sleep`.
- `init()` and `start()` do not rethrow hook failures. Assert `getCurrentState()` and `getCurrentError()`.
- A test sensor has no hub: registration is skipped, and `getParentHub()` throws. Keep hub calls out of code a
  test runs, or guard them with `hasParentHub()`.
- `stop()` the sensor in `@After`, even when the test failed, so no reader thread outlives the test.
- Non-trivial parsing and state logic needs a test that can fail. Show it with a PIT mutation run (below).

## Mutation run with PIT

Add to the driver module's `build.gradle`:

```groovy
plugins { id 'info.solidsoft.pitest' version '1.19.0' }

pitest {
    pitestVersion = '1.30.2'
    targetClasses = ['com.example.thermo.*']
    outputFormats = ['XML', 'HTML']
    timestampedReports = false
}
```

Run `./gradlew :sensorhub-driver-<driver>:pitest`. Count statuses from `build/reports/pitest/mutations.xml`, not the
console: its "Killed" count includes `TIMED_OUT`. Report them in ateam's words: `KILLED` is `detection`;
`SURVIVED` and `NO_COVERAGE` are `survivor`; `NON_VIABLE` is `invalid`; `TIMED_OUT`, `MEMORY_ERROR` and
`RUN_ERROR` are `inconclusive`.

```bash
grep -o 'status="[A-Z_]*"' build/reports/pitest/mutations.xml | sort | uniq -c
```

## A seam for the device

Put the transport behind a small interface and let the test supply a fake:

```java
interface ProbeLink extends Closeable {
    void open() throws IOException;
    ProbeFrame read() throws IOException, InterruptedException;  // blocks until a frame
}

public class ThermoSensor extends AbstractSensorModule<ThermoConfig> {
    // the test replaces this before start()
    Function<ThermoConfig, ProbeLink> linkFactory = TcpProbeLink::new;
    ...
}
```

```java
final class FakeProbeLink implements ProbeLink {
    final BlockingQueue<ProbeFrame> frames = new LinkedBlockingQueue<>();
    volatile boolean open;

    @Override public void open() { open = true; }
    @Override public ProbeFrame read() throws InterruptedException { return frames.take(); }
    @Override public void close() { open = false; }
}
```

The fake answers the questions a test asks: did the driver open the link, did it close it, what happens on a frame.
A second fake whose `open()` throws covers the unreachable-device scenario.

## Fixture

```java
public class ThermoSensorTest {
    ThermoSensor sensor;
    FakeProbeLink link;

    ThermoConfig config(String serial) {
        var c = new ThermoConfig();
        c.id = "thermo-test";
        c.name = "Test Probe";
        c.serialNumber = serial;
        return c;
    }

    @Before
    public void setUp() {
        link = new FakeProbeLink();
        sensor = new ThermoSensor();
        sensor.linkFactory = c -> link;
    }

    @After
    public void tearDown() throws Exception {
        if (sensor != null)
            sensor.stop();
    }
```

## Lifecycle: init, start, stop, restart

```java
    // spec: thermo-module / Lifecycle is restartable
    @Test
    public void initStartStopRestart() throws Exception {
        sensor.init(config("probe-001"));
        assertEquals(ModuleState.INITIALIZED, sensor.getCurrentState());
        assertNull(sensor.getCurrentError());
        assertEquals("urn:osh:sensor:thermo:probe-001", sensor.getUniqueIdentifier());

        sensor.start();
        assertEquals(ModuleState.STARTED, sensor.getCurrentState());
        assertTrue(link.open);
        assertTrue(sensor.isConnected());

        sensor.stop();
        assertEquals(ModuleState.STOPPED, sensor.getCurrentState());
        assertFalse(link.open);
        assertFalse(sensor.isConnected());

        sensor.start();                      // restart without re-init
        assertEquals(ModuleState.STARTED, sensor.getCurrentState());
        assertTrue(link.open);
    }

    // spec: thermo-module / Configuration is checked before any I/O
    @Test
    public void blankSerialFailsInitWithoutOpeningTheLink() throws Exception {
        sensor.init(config(" "));                    // @NotBlank: "serialNumber cannot be blank"
        assertEquals(ModuleState.LOADED, sensor.getCurrentState());
        assertNotNull(sensor.getCurrentError());
        // init() wraps the cause in SensorHubException("Cannot initialize module ...")
        assertTrue(sensor.getCurrentError().getCause().getMessage().contains("serialNumber"));
        assertFalse(link.open);
    }
```

Also cover, as the spec asks: `stop()` twice, `stop()` after `init()` without `start()`, a `start()` whose link
throws (state `STOPPED`, error set, nothing left running), and recovery by a new `init()` with a corrected config.

## Record schema

```java
    // spec: thermo-output-air-temperature / Output schema is self-describing
    @Test
    public void recordHasTimeFirstAndADefinitionOnEveryField() throws Exception {
        sensor.init(config("probe-001"));
        var rec = (DataRecord) sensor.output.getRecordDescription();

        assertEquals(ThermoOutput.NAME, rec.getName());
        assertNotNull(rec.getLabel());
        assertEquals(SWEConstants.DEF_SAMPLING_TIME, rec.getComponent(0).getDefinition());
        for (int i = 0; i < rec.getComponentCount(); i++) {
            var field = rec.getComponent(i);
            assertNotNull(field.getName() + " has no definition", field.getDefinition());
            assertNotNull(field.getName() + " has no label", field.getLabel());
        }
        assertEquals("Cel", ((Quantity) rec.getComponent("temperature")).getUom().getCode());
    }
```

## A published record, awaited on a latch

Register the listener after `init()`: `beforeInit()` replaces the output objects, so a listener on an old output
hears nothing.

```java
    // spec: thermo-output-air-temperature / Observations match the device reading
    @Test
    public void frameIsPublishedWithSecondsAndCelsius() throws Exception {
        sensor.init(config("probe-001"));
        var latch = new CountDownLatch(1);
        var received = new AtomicReference<DataBlock>();
        sensor.output.registerListener(e -> {
            if (e instanceof DataEvent) {
                received.set(((DataEvent) e).getRecords()[0]);
                latch.countDown();
            }
        });
        sensor.start();

        long t = 1_767_225_600_000L;                 // 2026-01-01T00:00:00Z
        link.frames.add(new ProbeFrame(t, 21.5, true));

        assertTrue("no record within 5 s", latch.await(5, TimeUnit.SECONDS));
        var rec = sensor.output.getRecordDescription().copy();
        rec.setData(received.get());
        assertEquals(t / 1000d, rec.getComponent("time").getData().getDoubleValue(), 1e-6);
        assertEquals(21.5, rec.getComponent("temperature").getData().getDoubleValue(), 1e-9);
        assertEquals(t, sensor.output.getLatestRecordTime());
    }
```

The expected values come from the frame the test wrote, not from the driver's own code, so the test is an
independent check.

## Nothing published after stop

```java
    // spec: thermo-module / No data before start or after stop
    @Test
    public void noRecordAfterStop() throws Exception {
        sensor.init(config("probe-001"));
        var count = new AtomicInteger();
        sensor.output.registerListener(e -> count.incrementAndGet());
        sensor.start();
        sensor.stop();

        link.frames.add(new ProbeFrame(System.currentTimeMillis(), 20.0, true));
        Thread.sleep(200);                           // negative check: a short, bounded wait
        assertEquals(0, count.get());
    }
```

A negative check cannot wait for an event, so it waits a short, fixed time. Keep that the only `sleep` in the suite.

## Parser and malformed input

Test the parser with byte arrays: a valid frame, a truncated frame, a bad checksum, an oversized length field, a
negative value where the protocol uses signed integers, and the device's sentinel for "no reading". For each bad
input, assert that the parser rejects it and that the reader keeps running: send a bad frame, then a good one, and
await the good one on a latch.

## Controls

Call `execCommand` directly from a test in the same package; it is `protected`.

```java
    // spec: thermo-control-probe-settings / Invalid commands are rejected
    @Test(expected = CommandException.class)
    public void intervalBelowMinimumIsRejected() throws Exception {
        sensor.init(config("probe-001"));
        sensor.start();
        var params = sensor.control.getCommandDescription().createDataBlock();
        params.setIntValue(0, 10);                   // below the allowed 100 ms
        params.setStringValue(1, "off");
        sensor.control.execCommand(params);
    }
```

Add a case that a valid command reaches the fake link, and one that a command after `stop()` is refused.

## What a unit test does not prove

A unit test sensor has no hub, so it does not show registration, datastreams, persistence or the API. Those are
end-to-end checks on a running node: the `osh-node` skill runs the node and its smoke test, and the `osh-consys`
skill proves each output through the Connected Systems API.
