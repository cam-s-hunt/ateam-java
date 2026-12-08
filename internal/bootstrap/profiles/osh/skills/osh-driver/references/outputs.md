# Driver Outputs (osh-core v2.0.5)

Paths: `core:` is `sensorhub-core/src/main/java/org/sensorhub/`, `swe:` is
`lib-ogc/swe-common-core/src/main/java/org/vast/`.

## The contract

`AbstractSensorOutput<T>` (`core: impl/sensor/AbstractSensorOutput.java`) extends `AbstractDataInterface<T>`
(`core: impl/data/AbstractDataInterface.java`). You inherit:

- `name` (the constructor rejects `null`), `parent` (and `parentSensor` for older code);
- `eventHandler`, one per output;
- `latestRecord` and `latestRecordTime` (starts at `Long.MIN_VALUE`, which means "no record yet");
- `log`, the parent module's logger.

You implement three methods from `IStreamingDataInterface` (`core: api/data/IStreamingDataInterface.java`):

| Method | Rule |
| --- | --- |
| `getRecordDescription()` | Return the same instance every call. Callers must not modify it; they `copy()` it first |
| `getRecommendedEncoding()` | Same rule |
| `getAverageSamplingPeriod()` | Seconds. `Double.NaN` is allowed only for an output with no regular rate |

`getLatestRecordTime()` must equal the time stamp of the `DataEvent` that carried that record.

## Building the record

Use the builders from `SWEHelper` (`swe: swe/SWEHelper.java`), or `GeoPosHelper`, which extends `VectorHelper`,
which extends `SWEHelper`, for positions and orientations. A thermometer output:

```java
static final String NAME = "airTemperature";

void init() {
    var swe = new SWEHelper();
    record = swe.createRecord()
        .name(NAME)
        .label("Air Temperature")
        .description("Air temperature measured by the probe")
        .definition(SWEHelper.getPropertyUri("AirTemperatureRecord"))
        .addField("time", swe.createTime()
            .asSamplingTimeIsoUTC()
            .label("Sample Time"))
        .addField("temperature", swe.createQuantity()
            .definition(SWEHelper.getCfUri("air_temperature"))
            .label("Temperature")
            .uomCode("Cel"))
        .addField("probeOk", swe.createBoolean()
            .definition(SWEHelper.getPropertyUri("ProbeStatus"))
            .label("Probe OK"))
        .build();
    encoding = swe.newTextEncoding(",", "\n");
}
```

Rules:

- **Time first, by definition.** `asSamplingTimeIsoUTC()` sets the definition `SWEConstants.DEF_SAMPLING_TIME`,
  ISO 8601 format and the UTC frame. The node finds the observation time with `SWEHelper.getTimeStampIndexer`,
  which searches by that definition and then by `DEF_PHENOMENON_TIME`. When neither is present, the node uses the
  event time stamp, which is the publish time. A field only named `time` gets no special treatment.
- **Label after the time call.** `asSamplingTimeIsoUTC()` also sets the label to `Sampling Time`; call `.label(...)`
  after it to change it.
- **A definition on every field.** osh-core v2.0.5 writes `definition` to SWE JSON only when it is set and does not
  check it. Client code that reads the schema by definition cannot find a field without one. The template's `data`
  field has none; add one when you copy it.
- **Definition URIs.** `SWEHelper.getPropertyUri`, `getQudtUri`, `getCfUri`, `getDBpediaUri` and `getEpsgUri` join
  a fixed prefix and the name you pass. They do not check that the term exists. Look the term up before you use it.
- **Names.** Field and output names are lowerCamelCase, without spaces or slashes. One unit per measurement.
- **Record label.** The datastream's name is `"<system name> - <record label>"`, or the output name when the label
  is empty.

## Publishing

The `DataEvent` constructor for drivers is `DataEvent(long timeStampMs, IStreamingDataInterface output,
DataBlock... records)` (`core: api/data/DataEvent.java`). It reads the system UID and output name from the output,
rejects an empty record list, and sets the feature of interest only when the driver has exactly one. A driver
with several features of interest uses the constructor that takes a `foiUID`.

```java
void publish(long sampleTimeMs, double celsius, boolean probeOk) {
    synchronized (publishLock) {
        DataBlock block = latestRecord == null ? record.createDataBlock() : latestRecord.renew();
        block.setDoubleValue(0, sampleTimeMs / 1000d);  // time field: seconds
        block.setDoubleValue(1, celsius);
        block.setBooleanValue(2, probeOk);
        latestRecord = block;
        latestRecordTime = sampleTimeMs;                 // milliseconds, same value as the event
        eventHandler.publish(new DataEvent(sampleTimeMs, this, block));
    }
}
```

Block indexes follow the flattened field order. A vector takes one index per coordinate, and a nested record takes
one index per leaf field.

Data published before `start()` registered the output, or from a sensor with no hub and no test listener, goes to
an empty listener list and is lost without an error.

## renew, clone, copy and createDataBlock

Checked in `swe: data/DataBlockDouble.java` and `swe: data/DataBlockMixed.java`:

| Call | Result |
| --- | --- |
| `createDataBlock()` (on the structure) | A new block sized for the structure as it is now |
| `renew()` | A new block of the same size, every value zero, `false` or `null` |
| `clone()` | A new block with its own array and the values copied |
| `copy()` | A new block object that shares the source's backing array; a write to one shows in the other |

Consequences:

- After `renew()`, every field you do not set is zero. Fill every field on every publish.
- Never publish a block, then change it or a `copy()` of it: listeners hold the block by reference.
- `renew()` keeps the old size. When a variable-size array or a choice changes shape, update the structure
  (`DataArray.updateSize(n)` or `DataChoice.setSelectedItem(...)`) and call `createDataBlock()` instead.
- `renew()` on a `null` `latestRecord` throws; keep the `null` check shown above.

## Threading

`BasicEventHandler.publish` is `synchronized` and calls every listener on your thread. A slow listener (a database
write) slows your reader. A listener that throws is caught and logged, and that record is lost for that listener.

`latestRecord` and `latestRecordTime` are plain fields. Publish each output from one thread, or under one lock as
above. For a high-rate output, hand records to a single-thread executor so the device reader never waits on
listeners and order is kept.

## Sampling period

Return the configured period in seconds when there is one. The template computes an average of recent intervals;
before the second sample its list is empty and the method returns `0/0`, which is `NaN`. A measured average must
return a finite fallback until it has data.

## Several outputs

Create each output in `doInit()` and add it with its own name. `getOutputs()` merges observation and status outputs
into one map keyed by name, so two outputs with one name leave only one. A base class that holds the publish code
and the config-derived sampling period keeps several outputs short.

## How an output becomes a datastream

At registration (`core: impl/system/SystemTransactionHandler.java`, `addOrUpdateDataStream`):

- the output name becomes the datastream's `outputName`, and the record structure's name is set to it;
- a datastream is found again by system UID and output name, so the same UID and name keep the same datastream
  across restarts;
- when the node already holds observations and the new structure or encoding is not compatible with the old one, it
  adds a new datastream version; a compatible change updates the existing one; no change does nothing.

Treat the UID, output names and field structures as a public contract. Changing them after release creates new
datastreams and breaks clients that bind to the old ones.

## Video

osh-core v2.0.5 has the parts, not a video helper: `RasterHelper.newRasterImage(...)` (`swe: swe/helper/`),
`SWEHelper.newBinaryEncoding(...)` and `SWEHelper.assignBinaryEncoding(...)`, and `BinaryBlockImpl.setCompression`
(`swe: data/BinaryBlockImpl.java`), whose value (for example `H264` or `JPEG`) tells players how to decode the
frame. Video helpers live in the add-ons repository's video driver modules; check the add-ons commit you build
against before you depend on one.

Rules for a video output:

- Use a binary encoding with a compressed block for the frame. A text encoding is wrong for frames.
- The frame size in bytes varies; set the frame payload per publish rather than relying on the nominal raster size.
- Publish from one executor thread, not from the capture or decode callback.
- Measure the frame rate for `getAverageSamplingPeriod()` and return a finite value before the second frame.
