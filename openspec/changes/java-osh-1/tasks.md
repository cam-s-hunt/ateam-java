# Tasks: java-osh-1

## 1. Approval

- [ ] 1.1 Owner approves `proposal.md` and `design.md` at the digest `task spec:queue` prints.
  Hold: OPEN-Q proposal awaits owner approval

## 2. Java support

- [ ] 2.1 D3: shared skip helper for `.gitmodules` paths, `.gradle`, Gradle `build` beside a Gradle script, Maven `target` beside `pom.xml`; used by `internal/testspec/check.go:96-107` and `internal/state/shortcut.go:26-56`. Accept: uncited Java tests under a `.gitmodules` path, `x/build/` beside `x/build.gradle` and `y/target/` beside `y/pom.xml` are not reported; the same under a non-build `build/` are; mutation dropping the `.gitmodules` branch gives `detection`.
- [ ] 2.2 D2: `internal/testspec/java.go` lexer and scanner beside `rust.go:30-244`; dispatch at `check.go:118-130`. Accept: JUnit 4 and 5 tests with and without citations (Javadoc and `@DisplayName` inside the stack), `@org.junit.Test`, a test inside a text block and a comment not declared, an unterminated text block fails closed; mutations to the annotation-name match and to text-block lexing give `detection`. Generated checks: `testing.F` fuzz of the lexer for no-panic and fail-closed on truncation, seeds from the fixtures.
- [ ] 2.3 `.java` in `shortcut.go:58-68`. Accept: a `// shortcut:` in a `.java` file is reported; mutation removing the entry gives `detection`.
- [ ] 2.4 D1, D5: `docs/adoption.md` *Java repositories* section (what works unchanged, Java-aware parts, PIT recipe and mapping, worktree submodule note, Gradle and Maven `task verify` examples); `docs/adoption.md:20,29`; `templates.go:177,205,256,287`; `.agents/protocol.md:54,68`; `AGENTS.md:61` and its `.agents/rules-index.md` row; `docs/test-attribution.md`. Accept: `internal/bootstrap` wording and parity tests updated and green.

## 3. OSH profile

- [ ] 3.1 D4: `profiles` in `internal/state/settings.go:31-40`, validated by `ateam doctor --check` (unknown name fails); `templateFiles` (`internal/bootstrap/reviewrecord.go:70`) adds the `osh-driver` skill and both adapters only when it names `osh`. Accept: init output without `profiles` is byte-identical to `main`; with it, the three files exist and doctor parity passes; doctor fails on `"profiles": ["nope"]`.
- [ ] 3.2 Write the three skills per design D4 "Skill content" and OQ1. Source: the owner's two private OSH reference repositories (local clones only; never named, quoted or linked), restated in our words, each API claim checked against `osh-core@v2.0.5` source with its `file:line` kept in the PR description, not the skill. Accept: a wording test pins `v2.0.5`, the per-worktree submodule step and the three wiring points; a grep of the skills for the private repositories' names, organisations, hosts and rule IDs finds nothing; the reviewer gets the topic checklists below.
  - 3.2a `osh-driver` covers: OSGi vs flat-classpath decision (profile keeps OSGi); the seven pieces of a minimal driver (Config, sensor module, output, Descriptor, `META-INF/services`, `build.gradle`, `config.json` entry); lifecycle hooks vs wrappers, states, `doInit` obligations, start/stop/re-init, SensorML description, connection handling; outputs (record building, time field first, `definition` on every field, publishing, `renew`/`clone`/`createDataBlock` semantics, threading, several outputs, output name to datastream, video); controls (contract, command structure, execution, status reporting, naming); module wiring (Config annotations, nested config, per-instance identity, Descriptor, discovery, `config.json` mapping, admin UI, Gradle-to-manifest metadata); OSGi bnd task, dependency decision table, Activator, what breaks in OSGi, native libraries; connectivity and recovery; identity, UID pattern and metadata; logging, errors, secrets; tests without hardware; the driver's own OpenSpec capability layout (module, connectivity, output, control, metadata, node verification) with scenario quality bar; a conformance checklist (automated checks, judgment items, red flags) mapped onto ateam's reviewer bar; README expectations; a gotchas list.
  - 3.2b `osh-node` covers: choosing the starting repository; clone and composite build; how the composite is wired; adding a module (three files); clone-path gotchas; building from published artifacts against a Maven repository the adopter names; running the node; smoke test (module started, observation readable); handoffs to the other two skills.
  - 3.2c `osh-consys` covers: enabling the service and its config, database dependency, verifying it started; the resource tree; reading, paging and latest-value traps; writing and command bodies and their error shapes; errors; pub/sub; encodings, `f=` selection, per-resource support, datastream schema, one observation in each format, custom formats.
- [ ] 3.3 D6: follow the skill in a scratch node outside this repository on JDK 17: simulated driver, `./gradlew build` green, cited tests, `ateam test-spec` green there, a PIT run with its mapped verdicts. Record commands, JDK version, exit codes and test counts here.

## 4. Verify and close

- [ ] 4.1 `task verify` and `ateam doctor --check` green; evidence recorded here.
- [ ] 4.2 After the approving review record: apply the spec deltas, archive this change in a document-only commit, and arm auto-merge.
