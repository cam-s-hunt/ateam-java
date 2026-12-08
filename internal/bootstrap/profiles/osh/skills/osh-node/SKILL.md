---
name: osh-node
description: Build, wire and run an OpenSensorHub node pinned to osh-core v2.0.5, then smoke-test it. Use to set up a node repository, add a driver or other module to a node, build from published artifacts, or find why a module never loads.
---

# Build and Run an OpenSensorHub Node

This skill makes a node distribution, starts it, and proves that one module runs in it. Write the driver with `osh-driver`. Query its data with `osh-consys`.

The source of truth is `osh-core` tag `v2.0.5` (Java 17, Gradle 8.10.2, JUnit 4.13) and the official node template `opensensorhub/osh-node-dev-template`. Context7 libraries `/opensensorhub/osh-core` and `/websites/opensensorhub` are an optional second source (ateam's context tooling guide). When they disagree with the `v2.0.5` source, the source wins. Open the file before you state a class name, config key or task name.

## 1. Choose the starting repository

| Start from | Use it when | You get |
| --- | --- | --- |
| `osh-node-dev-template` (default) | you write or change a driver, process or service | composite build: `include/osh-core` and `include/osh-addons` as submodules, `sensors/` and `processing/` auto-included |
| a node repository your team already has | the team already ships a node | the same wiring; apply steps 2 and 3 to it |
| a flat project on published artifacts | you change no OpenSensorHub code and a Maven repository you name serves 2.0.5 | no submodules; see step 7 |
| `osh-core` alone | you check a core change only | `build/distributions/osh-core-2.0.5.zip` with core modules and no driver of yours |

## 2. Clone, move the wrapper, pin osh-core

The template ships Gradle 7.3.3 and tracks `master` for both submodules (`.gitmodules`). Its `include/osh-core` pin is 136 commits behind `v2.0.5`. Fix both, in this order (pin, then wrapper), and commit the result:

```bash
git clone --recursive https://github.com/opensensorhub/osh-node-dev-template.git
cd osh-node-dev-template
git -C include/osh-core fetch --tags origin
git -C include/osh-core checkout v2.0.5
./gradlew wrapper --gradle-version 8.10.2   # runs on 7.3.3; points the wrapper at 8.10.2
./gradlew wrapper --gradle-version 8.10.2   # runs on 8.10.2; regenerates gradlew and the wrapper jar
./gradlew build                             # record this command's own exit status
git add gradlew gradlew.bat gradle/wrapper include/osh-core
git commit -m "build: pin osh-core v2.0.5 and Gradle 8.10.2"
```

This sequence was checked on JDK 17 against template `master` (`f8f2085`): the wrapper run and `./gradlew build` both exit 0, and the sample driver's 4 tests pass. When the first wrapper run fails, set `distributionUrl` in `gradle/wrapper/gradle-wrapper.properties` to `gradle-8.10.2-bin.zip` by hand, then run the wrapper task once. Use a JDK 17 or newer; `common.gradle` compiles to release 17.

Rules after the pin:

- Every git worktree has its own submodule checkout. Run `git submodule update --init` in every new worktree before the first build, including ateam's `.worktrees/<agent>-<topic>`.
- MUST NOT run `git submodule update --remote` on `include/osh-core`. The `branch = master` line moves it off `v2.0.5`.
- `include/osh-addons` stays at the template's pin. When you include an addon module, choose an addons commit that builds against `v2.0.5` and pin it the same way.
- ateam's test-spec and debt scans skip every path in `.gitmodules`, so upstream tests in `include/` do not count against you.

## 3. Know how the composite is wired

- `settings.gradle` sets `gradle.ext.oshCoreDir = "$includeDir/osh-core"` and calls `includeBuild` on it. osh-core is a separate included build.
- The root `build.gradle` applies `gradle.oshCoreDir + '/common.gradle'`. That file sets `oshCoreVersion = '2.0.5'`, group `org.sensorhub`, Java 17, JUnit 4.13 for tests, and the OSGi bundle task.
- Lines such as `implementation 'org.sensorhub:sensorhub-core:' + oshCoreVersion` resolve to projects in the included build. Gradle does not download them.
- `settings.gradle` includes every folder under `sensors/` and `processing/` that holds a `build.gradle`. The project name is the folder name.
- Services and storage modules from `include/osh-addons` need an explicit `include` and `projectDir` line. The commented examples in `settings.gradle` show the form.
- `./gradlew build` on the node builds only what the node needs from osh-core. It does not run osh-core's tests.

## 4. Add a module: three files

A module reaches a running node only when all three are true. The build does not warn when the third is missing.

1. **Included.** Put the module at `sensors/sensorhub-driver-foo/build.gradle` (or under `processing/`). The `sensors/` scan includes it as `:sensorhub-driver-foo`.
2. **Packaged.** Add `implementation project(':sensorhub-driver-foo')` to the root `build.gradle`, beside `:sensorhub-driver-template`. Without it the module compiles, but its jar is not in the zip's `lib/`.
3. **Configured.** Add an entry to `dist/config/config.json`. The file is a top-level JSON array.

```json
{
  "objClass": "com.example.foo.FooConfig",
  "moduleClass": "com.example.foo.FooSensor",
  "id": "8d1c2f0e-2b7a-4e55-9a51-3c0d7e6f1a42",
  "name": "Foo Sensor",
  "autoStart": true
}
```

- `objClass` names the module's config class. Gson uses it to pick the type (`ModuleConfigJsonFile`). `moduleClass` names the module class. When a module will not load, check these two first.
- `id` MUST be unique in the file. A duplicate stops the node from reading its configuration.
- String values expand `${env;NAME}`, `${prop;NAME}` and `${file;path}`, with `:default` after the name. Keep secrets out of the file this way. The node does not keep the `${...}` text, so a save from the Admin UI can write the expanded value back.
- The template itself shows the trap. Its driver template is in `lib/`, but `config.json` has no entry for it, so the node never loads it.
- A module added in the Admin UI is saved to the unzipped node's `config/config.json`, not to `dist/config/config.json`. Copy the entry back into the repository.

## 5. Avoid the clone-path traps

- The template README's first clone command has an en dash before `recursive`. Copy the second command, or type it.
- The clone folder is `osh-node-dev-template`. The README's `cd osh-node-template` does not exist.
- An empty `include/osh-core` fails at settings evaluation, before any compile. Run `git submodule update --init`.
- `tools/sensorhub-test/build.gradle` also depends on `:sensorhub-driver-template`. When you rename or delete that folder, edit both it and the root `build.gradle`.
- A module can depend on another project, as the commented `sensorhub-service-video` lines in the template driver's `build.gradle` show. Include that project too. Gradle's "project not found" error names the module that depends on it, not the one you left out.
- Two module folders with the same name anywhere under `sensors/` or `processing/` get the same project name.
- The template has no `gradle.properties`. When the Gradle daemon runs out of memory, copy osh-core's `org.gradle.jvmargs` line.

## 6. Build and record the exit status

```bash
./gradlew build > build.log 2>&1; echo "gradle exit=$?"
```

Record the exit status of `./gradlew build` itself. `./gradlew build | tail` reports the exit status of `tail`, so a failed build reads as passing. The template README uses `-x test`. A verification run MUST NOT skip tests.

The zip is `build/distributions/osh-node-0.0.0.zip`. The name comes from `distributionBaseName` and `version` in the root `build.gradle`. `./gradlew distZip` alone is the fast path when you only need the zip.

`task verify` for a node repository, in the shape of ateam's Gradle example:

```yaml
verify:
  cmds:
    - git submodule update --init
    - test "$(git -C include/osh-core describe --tags --exact-match)" = v2.0.5
    - ./gradlew build
    - ateam state spec-check
    - ateam test-spec
    - ateam doctor --check
```

The second line fails the gate when the submodule drifts off the pin.

- `ateam init` does not write a `Taskfile.yml`. The node repository needs its own, with the `verify` task above.
- The template driver's tests carry no `// spec:` line, so `ateam test-spec` fails on them. Remove the template module (`sensors/sensorhub-driver-template`, its `implementation project(...)` line in the root `build.gradle`, and the `tools/sensorhub-test` dependency on it), or replace it with your driver.

## 7. Build from published artifacts (optional)

Use this only when a Maven repository that you name serves every artifact the node needs at `2.0.5`. Neither group is on Maven Central: osh-core publishes `org.sensorhub` modules, and its `lib-ogc` libraries publish as `org.vast.opengis`. The repository must serve both groups. The project, its gotchas, and how to fill such a repository from source are in [published-artifacts.md](references/published-artifacts.md).

## 8. Run the node

```bash
cd build/distributions && unzip -q osh-node-0.0.0.zip && cd osh-node-0.0.0
./launch.sh > node.log 2>&1 &
```

- `launch.sh` runs `org.sensorhub.impl.SensorHub ./config/config.json ./db` with `-cp "lib/*"`, `-Dlogback.configurationFile=./config/logback.xml` and `-Djava.system.class.loader=org.sensorhub.utils.NativeClassLoader`. Keep the class loader flag; it loads native libraries. All paths are relative, so start it from the unzipped folder.
- `launch.sh` does not `exec` java. Stopping the shell job leaves the JVM running. Stop the java process by its own PID: `pgrep -f '^java .*org\.sensorhub\.impl\.SensorHub'` finds it. A bare `pkill -f org.sensorhub.impl.SensorHub` also matches, and kills, the shell that runs it. Run `./gradlew --stop` from the repository when you are done, so no Gradle daemon outlives the session.
- Configuration: `config/config.json` (copied from `dist/config/`). Module state: `./db/<moduleId>/`. Logs: the console, `.moduledata/log.txt`, and `.moduledata/<moduleId>/log.txt`. The H2 database in the template config is `data.dat`. Its `systemUIDs: []` keeps no history for any system: add your driver's UID (or a `*` pattern) before you expect stored observations. Delete `db/`, `.moduledata/` and `data.dat` between test runs.
- The HTTP port is the `httpPort` of the `org.sensorhub.impl.service.HttpServer` entry: 8181 in the template. The class default, 8080, applies only when the key is absent.
- URLs: `http://localhost:<port>/sensorhub/admin` (Admin UI; template users `admin`/`admin`) and `http://localhost:<port>/sensorhub/api` (Connected Systems API). Change the default passwords before the node leaves your machine.

## 9. Smoke-test the running node

```bash
PORT=$(jq -r '.[] | select(.moduleClass == "org.sensorhub.impl.service.HttpServer") | .httpPort' config/config.json)
BASE="http://localhost:$PORT/sensorhub/api"
for i in $(seq 60); do curl -s -o /dev/null "$BASE" && break; sleep 1; done   # -s: a refused connection is expected while it starts
grep -F "Module 'Foo Sensor' [8d1c2f0e-2b7a-4e55-9a51-3c0d7e6f1a42] started" node.log
grep -E "Cannot (load|initialize|start) module|Error in module" node.log   # MUST print nothing
curl -fsS "$BASE/datastreams?system=<system-uid>&f=json"
curl -fsS "$BASE/datastreams/<datastream-id>/observations?f=json&limit=1"
```

- A 200 from `/sensorhub/api` proves the node is up, not that your module loaded. The registry logs `Module '<name>' [<id>] started` for each module that reaches STARTED. Use the `name` and `id` from your `config.json` entry.
- Pass when the start line is present, the error grep is empty, the system's datastream is listed, and an observation with a `result` comes back.
- The template config sets `requireAuth: false` on the Connected Systems API. When you turn auth on, read the password from an environment variable, never from the command line.
- Find system IDs, paging, the latest-value and persistence traps, and encodings in `osh-consys`.

Record the commands, the gradle exit status, the tested commit, and the two grep results.

## 10. Hand off

| Next | Skill |
| --- | --- |
| Write or fix the driver: lifecycle, outputs, controls, tests without hardware | `osh-driver` |
| Read systems, datastreams, observations and commands; prove outputs end to end | `osh-consys` |
| Pick verification gates and record evidence | `preflight` |

End with one or two lines: what you skipped or did not check (for example, auth on, addons modules, an artifact build) and any residual risk.
