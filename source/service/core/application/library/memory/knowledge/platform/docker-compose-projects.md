---
key: recipe/docker-compose-projects
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile, assistant]
tags: [docker, compose, docker-compose, dind, database]
evidence: [matrix-fastapi-compose]
---
# Repo ships docker-compose.yml: there is no usable Docker daemon in the environment, translate it to native steps

Applies when the repo has docker-compose.yml/compose.yaml and the agent is tempted to write `docker compose up` in RUN. Observed attempts: `docker info` in SETUP exits 1 ("failed to connect to the docker API at unix:///var/run/docker.sock"); installing docker/dind inside the environment and starting dockerd also failed (RUN exited before listening). Do not build on docker-in-docker.

Instead read the compose file and map each service:
- the web/app service -> the preview process in WORKFLOWS.SCRIPTS.RUN, listening on the port its `ports:` maps (container side) and declared in IMAGE.PORTS;
- a database service (postgres, mysql, redis) -> distro package installed in IMAGE.BUILD and started in SETUP (see the Postgres note);
- its `environment:` entries -> WORKFLOWS.ENVIRONMENT.VARIABLES with localhost instead of the compose service name (`db` -> `localhost`);
- `command:`/Dockerfile CMD -> RUN; Dockerfile RUN/COPY steps -> BUILD/SETUP equivalents.
This passed for a FastAPI+Postgres compose project (python slim + apt postgresql + uvicorn). Services that only exist as vendor images with no distro package (custom proprietary images) cannot be reproduced this way: say so in the explanation rather than faking them.
Verify: the app answers on its port with the database connected (an endpoint that touches the DB).
