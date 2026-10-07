---
key: recipe/jvm-jdk-in-image
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile]
tags: [jvm, java, gradle, maven, kotlin, spring, ktor]
evidence: [matrix-ktor, matrix-kotlin-spring, matrix-spring-boot]
---
# JVM projects (Gradle/Maven): install a JDK in IMAGE.BUILD, the wrapper does not bring one

Applies when the repo has gradlew/mvnw, build.gradle(.kts) or pom.xml. The wrappers only download Gradle/Maven; they need a JDK on PATH. Seen without it: "ERROR: JAVA_HOME is not set and no 'java' command could be found", and VERIFY "java: not found" (exit 127).

What worked (all three JVM repos): a plain distro base plus apt, matching the Java version the build file asks for (java.version / jvmToolchain / sourceCompatibility; 17 and 21 were both needed):
```
BASE: "ubuntu:24.04"
BUILD:
  - RUN: "apt-get update && apt-get install -y --no-install-recommends openjdk-21-jdk-headless curl ca-certificates git && rm -rf /var/lib/apt/lists/*"
VERIFY:
  - RUN: "java -version && curl --version"
```
Use the *-jdk (not -jre) package: Gradle/Kotlin compile needs javac. Ubuntu 22.04 ships openjdk-17, 24.04 ships 17 and 21; pick the base whose apt has the version.
In SETUP call the wrapper (`./mvnw package -DskipTests`, `./gradlew build -x test`); add `chmod +x ./gradlew` if it fails with permission denied. The first build downloads the wrapper distribution and all dependencies, so it is slow (minutes); that is normal, do not "fix" it by changing tools.
Verify: VERIFY passes with `java -version`; SETUP finishes without a JAVA_HOME error.
