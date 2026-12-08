# Module Wiring: Config, Descriptor, Discovery, config.json (osh-core v2.0.5)

Paths: `core:` is `sensorhub-core/src/main/java/org/sensorhub/`, `ui:` is
`sensorhub-webui-core/src/main/java/org/sensorhub/ui/`.

## The Config class

`YourConfig extends SensorConfig extends ModuleConfig extends ModuleConfigBase`. Inherited fields, which you must
not declare again:

| Field | From | Meaning |
| --- | --- | --- |
| `moduleClass`, `name` | `core: api/module/ModuleConfigBase.java` | Module class to load; display name |
| `id`, `description`, `autoStart` | `core: api/module/ModuleConfig.java` | Local module ID; text; start at boot (default `false`, also read from a legacy `enabled` key) |
| `sensorML`, `lastUpdated` | `core: api/sensor/SensorConfig.java` | Optional SensorML document; description time |

`SensorConfig` also has `getLocation()` and `getOrientation()`, which a config overrides to give a fixed position.

Write config as public fields with defaults and a public no-argument constructor; the registry creates config
objects by reflection. Only public, non-static, non-transient fields appear in the admin form. Do not keep runtime
objects (sockets, threads, parsers) in a config class.

```java
public class ThermoConfig extends SensorConfig {
    @DisplayInfo.Required          // admin form: must not be empty
    @NotBlank                      // init(): javax.validation.constraints.NotBlank
    @DisplayInfo(label = "Serial Number", desc = "Probe serial number; forms the system UID")
    public String serialNumber = "probe-001";

    @DisplayInfo(label = "Host", desc = "Probe address on the local network")
    @DisplayInfo.FieldType(DisplayInfo.FieldType.Type.REMOTE_ADDRESS)
    public String host = "192.168.0.50";

    @DisplayInfo(label = "Sample Interval (ms)", desc = "Time between two readings")
    @DisplayInfo.ValueRange(min = 100, max = 60000)
    public int sampleIntervalMs = 1000;

    @DisplayInfo(label = "Password", desc = "Probe password; use ${env;THERMO_PASSWORD} in config.json")
    @DisplayInfo.FieldType(DisplayInfo.FieldType.Type.PASSWORD)
    public String password;

    public ThermoConfig() {
        this.moduleClass = ThermoSensor.class.getCanonicalName();
    }
}
```

Setting `moduleClass` in the constructor lets a hand-written `config.json` entry omit it.

## What checks the config, and where

Two places read the annotations, and they check different things.

**At `init()`:** `AbstractModule.beforeInit()` runs `ConfigValidator` (`core: utils/ConfigValidator.java`) on the
public fields of the config object itself; it does not walk into nested config objects. It checks:

- `@DisplayInfo.Required` and `@NotNull`: the value is not `null`. An empty string passes.
- `@DisplayInfo.ValueRange(min, max, minExclusive, maxExclusive)`: a numeric field, read as `long`, so a
  `double` is truncated first. The defaults are `min = 0` and `max = Integer.MAX_VALUE`; set `min` for negative
  values.
- The `javax.validation` annotations `@Min`, `@Max`, `@Positive`, `@PositiveOrZero`, `@Negative`,
  `@NegativeOrZero`, `@NotEmpty`, `@NotBlank`, `@Size` and `@Pattern`. osh-core exports `validation-api`
  2.0.1.Final, so a driver can use them without a new dependency.

A failed check makes `init()` report the error and return the module to `LOADED`.

**In the admin form:** `GenericConfigForm` (`ui: GenericConfigForm.java`) adds a required-value check only to
`String`, `int` and `Integer` fields, and turns `ValueRange` into an integer range check. `FieldType` changes the
widget only for `MODULE_ID`, `SYSTEM_UID`, `REMOTE_ADDRESS` and `PASSWORD`.

So: use `@NotBlank` for a string that must not be empty, and check anything else (a nested object, a cross-field
rule, a host that must resolve) in `doInit()` before any I/O, with a message that names the field and never prints a
secret.

## Nested config

- **Plain value objects.** Give the field a default instance (`= new ProbeLimits()`) so the form shows a filled
  sub-form. Nested objects are not checked by `ConfigValidator`.
- **Communication provider.** Declare `public CommProviderConfig<?> commSettings;`. The form lets the user pick an
  installed provider, and the JSON object needs its own `objClass`. osh-core v2.0.5 ships TCP and UDP providers
  (`core: impl/comm/TCPCommProvider.java`, `UDPCommProvider.java`); serial providers are separate add-on modules.
  The driver loads the provider at start, owns it, and stops it in `doStop()`.

## Per-instance identity

Every instance needs a distinct value in the field that forms the UID suffix (here `serialNumber`). Two instances
with the same value produce one UID, and the second registration fails with `A system with UID ... is already
registered` (`core: impl/system/DefaultSystemRegistry.java`).

## The Descriptor

```java
public class ThermoDescriptor extends JarModuleProvider implements IModuleProvider {
    @Override
    public Class<? extends IModule<?>> getModuleClass() { return ThermoSensor.class; }

    @Override
    public Class<? extends ModuleConfig> getModuleConfigClass() { return ThermoConfig.class; }
}
```

Override both methods. `JarModuleProvider` (`core: impl/module/JarModuleProvider.java`) gets them from
`ModuleUtils.getModuleInfo`, which returns `null` for both. Discovery then calls
`moduleClass.isAssignableFrom(null)` (`core: impl/module/ModuleClassFinder.java`), which throws a
`NullPointerException` that only `ServiceConfigurationError` handling surrounds, so the whole add-module list fails.

`JarModuleProvider` reads name, description, version and vendor from the jar manifest of the Descriptor's own jar:

| Gradle | Manifest attribute | Admin UI column |
| --- | --- | --- |
| `description = '...'` | `Bundle-Name` | Module type |
| `ext.details = '...'` | `Bundle-Description` | Description |
| `version = '...'` | `Bundle-Version` | Version |
| `osgi { manifest { attributes('Bundle-Vendor': '...') } }` | `Bundle-Vendor` | Author |

osh-core's `common.gradle` writes these into the OSGi manifest and copies that manifest into the plain jar. With no
manifest (classes run from an IDE), the provider returns the attribute names as text, and the name falls back to the
module class's simple name.

## Discovery

The file `src/main/resources/META-INF/services/org.sensorhub.api.module.IModuleProvider` holds one fully qualified
Descriptor class name per line.

- Flat class path: `ModuleClassFinder` runs `ServiceLoader` over the class path. A missing file hides the driver
  from the add-module list, but a `config.json` entry still loads, because the class is found by name.
- OSGi: `OshBundleActivator` runs `ServiceLoader` over the bundle's own class loader and registers each provider
  as an OSGi service. Without the file the provider is never registered and the module class is not found.
- A wrong class name in the file is logged as `java.util.ServiceConfigurationError`; search the node log for it.

## config.json

The node's `config.json` is a JSON array of module configs (`core: impl/module/ModuleConfigJsonFile.java`):

```json
{
  "objClass": "com.example.impl.sensor.thermo.ThermoConfig",
  "moduleClass": "com.example.impl.sensor.thermo.ThermoSensor",
  "id": "5b1e0c2a-4c1f-4f0e-9d0a-thermo000001",
  "name": "Greenhouse Probe 1",
  "autoStart": true,
  "serialNumber": "probe-001",
  "host": "192.168.0.50",
  "sampleIntervalMs": 1000,
  "password": "${env;THERMO_PASSWORD}"
}
```

- `objClass` names the **config** class. Gson reads it at every nesting depth. Nested classes use `$`
  (`Outer$Inner`). A wrong `objClass` makes the whole file fail with `Error while parsing module config file`, and
  the node does not boot.
- `moduleClass` names the sensor class. A wrong one fails only that module, at load.
- `id` must be unique in the file; a duplicate also stops the boot. Without an `id`, the registry makes a random
  one at each load, so module state and the per-module log folder change at every restart. Always write one.
- Every string goes through `ModuleUtils.expand`: `${NAME}` reads a system property, then an environment variable;
  `${env;NAME}`, `${prop;NAME}` and `${file;path}` force the source; `:default` gives a fallback. There is no
  escape for a literal `${`, and on Windows the `:` in an absolute path clashes with the default separator.
- Several instances are several entries with distinct `id` and serial values.

Wiring the entry into a node and running it is the `osh-node` skill's job.

## Admin UI

- The tab follows the config class: `SensorConfig` puts the module under Sensors (`ui: AdminUI.java`).
- A module added from the UI gets `moduleClass` from the Descriptor, a random `id`, the name `New <module name>`,
  and `autoStart = false`.
- The module panel's README tab (`ui: DefaultModulePanel.java`, `ui: ReadmePanel.java`) loads `README.md` through
  `configClass.getResourceAsStream`, so the file must sit in the jar at the config class's package path. When it is
  missing, the panel shows the path and a Gradle snippet. A task that copies the module README there before
  `processResources`:

```groovy
tasks.register('copyReadme', Copy) {
    from "${projectDir}/README.md"
    into "${projectDir}/src/main/resources/com/example/impl/sensor/thermo"
    onlyIf { file("${projectDir}/README.md").exists() }
}
processResources { dependsOn copyReadme }
```

Add the copied file to `.gitignore` so the module root README stays the only source.
