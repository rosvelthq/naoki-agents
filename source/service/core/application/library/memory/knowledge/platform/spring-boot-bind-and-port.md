---
key: recipe/spring-boot-bind-and-port
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile]
tags: [spring, spring-boot, maven, gradle, kotlin, ktor, binding]
evidence: [matrix-spring-boot, matrix-kotlin-spring, matrix-ktor]
---
# Spring Boot / Ktor: pass server.port and server.address to follow $PORT on all interfaces

Spring Boot (Maven or Gradle) takes its listen address from properties; a launcher argument or env var overrides application.properties without editing the repo.

Working RUN lines (preview port = first IMAGE.PORTS entry, exported as $PORT):
```
# Maven
./mvnw spring-boot:run -Dspring-boot.run.arguments="--server.port=${PORT:-8080} --server.address=0.0.0.0"
# Gradle
./gradlew --no-daemon bootRun --args="--server.port=${PORT:-8080} --server.address=0.0.0.0"
```
Env form (also worked, set under WORKFLOWS.ENVIRONMENT.VARIABLES): SERVER_ADDRESS: "0.0.0.0" and SERVER_PORT. Note ENVIRONMENT values are not shell-expanded, so write a literal port there, or keep the ${PORT:-...} form inside the RUN command.
Ktor with the default embedded server ran as plain `./gradlew --no-daemon run` and was reachable on 8080 with PORTS ["8080"]; no flag was needed there. Check the app's application.conf/yaml (ktor.deployment.port / host) before adding flags.
Maven repos: SETUP `chmod +x mvnw` then `./mvnw package -DskipTests`; use the Spring Boot plugin goal in RUN so no jar path guessing is needed.
Verify: smoke reports the port listening on all interfaces; a loopback-only message means the address flag did not apply.
