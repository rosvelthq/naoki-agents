---
key: recipe/gradle-memory-no-daemon
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile]
tags: [gradle, jvm, kotlin, memory, oom]
evidence: [matrix-kotlin-spring, matrix-ktor]
---
# Gradle builds die with 'daemon disappeared unexpectedly': give the workflow memory and use --no-daemon

Symptom (seen in SETUP smoke): `FAILURE: Build failed ... Gradle build daemon disappeared unexpectedly (it may have been killed or may have crashed)`; the daemon log shows -Xmx512m. The build VM ran out of memory, the daemon was killed.

What worked in both Gradle repos:
```
WORKFLOWS:
  ENVIRONMENT:
    MEMORY: "4Gi"          # CPU: "2" was also set for the Kotlin/Spring one
    VARIABLES:
      GRADLE_OPTS: "-Dorg.gradle.jvmargs=\"-Xmx1024m -XX:MaxMetaspaceSize=384m\" -Dkotlin.compiler.execution.strategy=in-process"
  SCRIPTS:
    SETUP:
      - RUN: "./gradlew --no-daemon build -x test"
    RUN:
      - RUN: "./gradlew --no-daemon run"      # or bootRun
```
- `--no-daemon` avoids a second long-lived JVM; for Kotlin add `-Dkotlin.compiler.execution.strategy=in-process` so the Kotlin compiler daemon is not spawned either.
- MEMORY is a WORKFLOWS.ENVIRONMENT field (a size string such as "4Gi"), not a variable.
- Skip tests in SETUP (`-x test`): the goal is a running preview, and tests add time and flakiness.
Verify: SETUP exits 0 and RUN prints the framework's "started"/"listening" line.
