# OSGi Packaging and Dependencies (osh-core v2.0.5)

Gradle conventions come from osh-core's `common.gradle`, which the node template applies to every subproject
(`apply from: gradle.oshCoreDir + '/common.gradle'`). Java paths are relative to
`sensorhub-core/src/main/java/org/sensorhub/`.

## Two ways a node loads a driver

| | Flat class path | OSGi (Felix) |
| --- | --- | --- |
| Launcher | `java -cp "lib/*" org.sensorhub.impl.SensorHub config.json db` (the template's `dist/scripts/launch.sh`) | `org.sensorhub.impl.osgi.SensorHubOsgi` from `sensorhub-core-osgi`, which installs jars from a `bundles` folder |
| Jar used | The plain jar | The `*-bundle.jar` from the `osgi` task |
| Module discovery | `ServiceLoader` over the class path | `OshBundleActivator` registers each provider as an OSGi service |
| `Import-Package`, `Bundle-ClassPath` | Ignored | Enforced |
| Manifest attributes read | `Bundle-Name`, `Bundle-Description`, `Bundle-Version`, `Bundle-Vendor` | Same, plus the OSGi headers |

This profile keeps both: the template's node runs the flat class path, and the module still builds a bundle. The
Java sources are the same in both modes.

## What the osgi task does

`common.gradle` defines `task osgi(type: aQute.bnd.gradle.Bundle)` with `archiveClassifier = 'bundle'`, and
`assemble` depends on it. For each module it computes:

| Header | How |
| --- | --- |
| `Import-Package` | Every package of `compileClasspath` jars that are not embedded |
| `-exportcontents` | The module's own packages plus the packages of `embeddedApi` jars |
| `Bundle-ClassPath` | `lib/<jar name>` for each embedded jar whose file name is also on `runtimeClasspath`, then `.` |
| `Bundle-Activator` | Your value; when absent, the first class whose name ends in `Activator` |
| `Bundle-NativeCode` | Generated from `src/main/resources/lib/native/{os}/{arch}/` |
| `-dsannotations` | `!*` (no Declarative Services scan; the service file is the mechanism) |

In an `afterEvaluate` block it sets `Bundle-SymbolicName` (group and name), `Bundle-Name` from `description`,
`Bundle-Description` from `ext.details`, `Bundle-Version` from `version`, and a build number from git. Then it
copies the OSGi manifest into the plain jar's manifest. That copy is how a flat class path node gets the admin UI
metadata.

## The module build file

```groovy
description = 'Thermo Probe Driver'
ext.details = 'Reads air temperature from a networked thermo probe'
version = '1.0.0'

dependencies {
    implementation 'org.sensorhub:sensorhub-core:' + oshCoreVersion
    testImplementation 'junit:junit:4.13'
}

test {
    useJUnit()
}

osgi {
    manifest {
        attributes('Bundle-Vendor': 'Example Org')
        attributes('Bundle-Activator': 'com.example.impl.sensor.thermo.Activator')
    }
}
```

`common.gradle` already adds `junit:junit:4.13` to every subproject's tests; the template module asks for 4.13.1.
Pick one and keep it. Use `oshCoreVersion`, never a literal core version.

## The Activator

```java
package com.example.impl.sensor.thermo;

import org.sensorhub.utils.OshBundleActivator;

public class Activator extends OshBundleActivator {
}
```

`OshBundleActivator.start` (`utils/OshBundleActivator.java`) loads `IModuleProvider` services with the bundle's own
class loader and registers each one as an OSGi service. Name the class in `Bundle-Activator` yourself: the
fallback picks any `*Activator` class it finds first.

## Choosing a dependency configuration

`common.gradle` adds three configurations: `embeddedApi`, `embeddedImpl` and `embedded` (which extends both).
`api` extends `embeddedApi` and `implementation` extends `embeddedImpl`, so an embedded dependency is also an
ordinary compile and runtime dependency on the flat class path.

| Configuration | Visible to modules that depend on yours | Copied into the bundle's `lib/` | Exported by the bundle | Imported from another bundle |
| --- | --- | --- | --- | --- |
| `implementation` | No | No | No | Yes |
| `api` | Yes | No | No | Yes |
| `embeddedImpl` | No | Yes | No | No |
| `embeddedApi` | Yes | Yes | Yes | No |

Decide per dependency:

1. **Another OSH module already exports it** (above all `sensorhub-core`): `implementation`. Core embeds and
   exports its own libraries, including the SWE and SensorML libraries, Jetty 9.4, `validation-api` and
   `failsafe` (see `sensorhub-core/build.gradle`), so do not embed a second copy of those.
2. **A third-party library no bundle exports, used only inside your driver**: `embeddedImpl`.
3. **A third-party library whose types appear in your public API for other modules**: `embeddedApi`.
4. **Only tests need it**: `testImplementation`.

Check the Ponytail ladder first: a library already in core's closure needs no new line at all.

## What breaks only under OSGi

| Mistake | What you see |
| --- | --- |
| A third-party library on `implementation` that no bundle exports | The bundle does not resolve (missing `osgi.wiring.package`), its activator never runs, and the module never appears |
| Gradle replaced an embedded jar's version during conflict resolution | `Bundle-ClassPath` lists only names present on `runtimeClasspath`, so the jar can sit in `lib/` but not on the bundle class path: `NoClassDefFoundError` under OSGi only. Pin embedded versions and read the generated header after a dependency change |
| A dependency only on `runtimeOnly` | Imports come from `compileClasspath`, so it is neither imported nor embedded |
| Reflection on a package you do not import | `ClassNotFoundException`. core itself uses `DynamicImport-Package` for one such package; declare the import, or embed the library |
| No `Bundle-Activator`, or the wrong class name | The bundle starts but registers no provider; the driver is missing from the add-module list |
| The service file missing | Same as above |

To build the plain jar without the bundle while you debug, run `./gradlew build -x osgi`, and do not commit a
build that depends on that flag.

## Native libraries

Put each native library at exactly `src/main/resources/lib/native/{os}/{arch}/{file}`. Any other depth fails the
build with `Invalid native library path in resource folder`. The `osgi` task turns the folder into
`Bundle-NativeCode`, which Felix uses to extract the library. Each platform you ship must have its own folder;
the header has no optional clause.

On the flat class path, `NativeClassLoader` (`utils/NativeClassLoader.java`) finds the library. The launcher must
make it the system class loader with `-Djava.system.class.loader=org.sensorhub.utils.NativeClassLoader`; the
template's `launch.sh` does. It maps `os.name` to `linux`, `macosx`, `solaris` or `windows` and `amd64` to `x86_64`,
looks under `lib/native/{os}/{arch}/` in the jars, extracts the file to a temporary folder, and falls back to
`java.library.path`. Load the library through the system class loader so `NativeClassLoader` is asked.

Libraries that unpack their own natives from their jars (JavaCPP-based ones, for example) do not use this folder.
Embed such a library in one bundle only; two bundles exporting the same packages conflict.

## If you drop OSGi

Delete `Activator.java` and the `osgi {}` block. Without the `osgi` block you lose `Bundle-Vendor`; without
`common.gradle` (a build that does not apply it) you also lose the other three attributes, the `embedded*`
configurations and the `osgi` task. Then write the attributes yourself:

```groovy
jar {
    manifest {
        attributes('Bundle-Name': project.description,
                   'Bundle-Description': project.ext.details,
                   'Bundle-Version': project.version,
                   'Bundle-Vendor': 'Example Org')
    }
}
```

Keep the `META-INF/services` file; flat class path discovery needs it too. Record the decision in `design.md`.
