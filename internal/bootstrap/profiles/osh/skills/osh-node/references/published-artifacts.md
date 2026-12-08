# Building a node from published artifacts

Use this path only when you change no OpenSensorHub code and a Maven repository that you name serves every artifact the node needs at `2.0.5`. Otherwise use the composite build in `SKILL.md`.

## What the repository must serve

- `org.sensorhub:*` at `2.0.5`: the modules in osh-core's `settings.gradle`, such as `sensorhub-core`, `sensorhub-core-osgi`, `sensorhub-datastore-h2`, `sensorhub-service-swe`, `sensorhub-service-consys`, `sensorhub-webui-core` and `sensorhub-webui-widgetset`.
- `org.vast.opengis:*` at `2.0.5`: the `lib-ogc` libraries (`swe-common-core`, `sensorml-core`, `ogc-services-*` and others). The `org.sensorhub` modules depend on them.
- Every driver or addon module the node uses, built against `oshCoreVersion` `2.0.5`. A module's POM records the `sensorhub-core` version it was built with. Mixed versions resolve to whichever version Gradle picks, which hides the mismatch.

Neither group is on Maven Central. Prove resolution before you build:

```bash
./gradlew dependencies --configuration runtimeClasspath > deps.log 2>&1; echo "exit=$?"
grep -c FAILED deps.log   # MUST print 0
```

## The project

Copy `dist/scripts/`, `dist/config/` and `web/` from the node template. Without them the zip has no `launch.sh`, no `config.json`, and no static web root (`staticDocsRootDir` in the HTTP server entry).

`settings.gradle`:

```groovy
rootProject.name = 'osh-node'
```

`build.gradle`:

```groovy
plugins {
    id 'java'
    id 'distribution'
}

def oshCoreVersion = '2.0.5'

repositories {
    mavenCentral()
    maven {
        url = System.getenv('OSH_MAVEN_URL')          // the repository you name
        credentials {                                  // remove when the repository allows anonymous reads
            username = System.getenv('OSH_MAVEN_USER')
            password = System.getenv('OSH_MAVEN_TOKEN')
        }
    }
}

dependencies {
    implementation "org.sensorhub:sensorhub-core:$oshCoreVersion"
    implementation "org.sensorhub:sensorhub-core-osgi:$oshCoreVersion"
    implementation "org.sensorhub:sensorhub-datastore-h2:$oshCoreVersion"
    implementation "org.sensorhub:sensorhub-service-swe:$oshCoreVersion"
    implementation "org.sensorhub:sensorhub-webui-core:$oshCoreVersion"
    implementation "org.sensorhub:sensorhub-service-consys:$oshCoreVersion"
    // implementation "com.example:sensorhub-driver-foo:1.0.0"
}

distributions {
    main {
        distributionBaseName = 'osh-node'
        contents {
            from 'dist/scripts'
            into('config') { from 'dist/config' }
            into('web') { from 'web' }
            into('lib') { from configurations.runtimeClasspath }
        }
    }
}
```

The dependency list matches the template's root `build.gradle`. Add a `config.json` entry for each driver, as step 4 of `SKILL.md` says; a jar in `lib/` alone loads nothing.

## Gotchas

- Keep credentials in environment variables or `~/.gradle/gradle.properties`, never in the committed `build.gradle`.
- A repository that needs credentials and gets none usually answers 401. Gradle can report this as a missing artifact. Check the credentials before you hunt for the artifact.
- Gradle refuses a plain `http://` repository. Add `allowInsecureProtocol = true` inside that `maven { }` block only for a repository on a network you trust.
- osh-core's `common.gradle` publishes to GitHub Packages (`maven.pkg.github.com/opensensorhub/osh-core`). GitHub Packages needs a token even to read. Whether it serves `2.0.5` was not checked; confirm before you depend on it.

## Filling your repository from source

When your repository lacks the artifacts, build them from the `v2.0.5` tag. osh-core's `common.gradle` fails `generateMetadataFileForMavenJavaPublication` when `GITHUB_ACTOR` or `GITHUB_TOKEN` is unset, and `publishToMavenLocal` depends on that task. For a local publish, set both to placeholder values:

```bash
git -C include/osh-core describe --tags --exact-match   # MUST print v2.0.5
cd include/osh-core
GITHUB_ACTOR=local GITHUB_TOKEN=unused ./gradlew publishToMavenLocal > publish.log 2>&1; echo "exit=$?"
```

This writes both groups to `~/.m2/repository`. Moving them to your team's repository uses that repository's own upload tooling and is outside this skill. The command was read from the source, not run, when this skill was written.
