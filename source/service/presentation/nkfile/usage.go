package main

import (
	"fmt"
	"io"
)

func printUsage(w io.Writer) {
	fmt.Fprint(w, `nkfile — local presentation of Naoki environments

  lint → plan → build → up (SETUP) → exec | script run → down

Context (before the keyword):
  -p <PROJECT>   runtime project
  -t <SERVICE>   narrow to one service of it

Offline:
  lint         sanity, schema and domain rules over NAOKIFILEs
  yamlfmt      canonical YAML for NAOKIFILE and NSCRIPT documents
  plan         resolved services, env, NKI and peers — dry run of up

Scripts (ad-hoc YAML, outside any NAOKIFILE):
  script lint  domain rules and unresolved variables
  script run   run it here, or with -t inside that service

Runtime:
  build   IMAGE.BUILD → VERIFY. Stays in the local daemon unless --publish
  up      boot the group → SETUP → return. Never starts RUN/SERVE
  exec    run one WORKFLOWS.SCRIPTS entry — in -t, or across the whole project
  down    destroy the project

Documents are given by content, not by path:
  --path <f>   read a file (a directory resolves to <dir>/.naoki/NAOKIFILE)
  --text <s>   inline content
  -            stdin
  A bare argument is treated as --path.

Services are a NAOKIFILE source plus a working tree:
  --service project              dir  <DIR>
  --service project              repo <URL> [BRANCH]
  --service file <PATH>          dir  <DIR>
  --service file <PATH>          repo <URL> [BRANCH]
  --service text <CONTENT>       dir  <DIR>
  --service text <CONTENT>       repo <URL> [BRANCH]
  Default: --service project dir .

Variables and routing:
  --dotenv <f>       KEY=VALUE file (repeatable, later wins)
  --envvar <K=V>     single overlay (repeatable, beats --dotenv)
  --target <tier>    development | preview | production
  --proxy [h[:p]]    local edge: apex index on the port; {slug}.{host} per service
                     (slug = nki.service.<slug>.port). Port 0 picks a free one.

Examples:
  nkfile lint ./api ./web
  nkfile yamlfmt ./api/.naoki/NAOKIFILE --check
  nkfile plan --service project dir ./api --service project dir ./web --proxy
  nkfile script lint ./deploy.yml --envvar TAG=v1
  nkfile -p stack-a up --service project dir ./api --proxy apps.localhost:12000
  nkfile -p stack-a exec RUN        # every service that declares it, in parallel
  nkfile -p stack-a -t api exec RUN # just that one, attached
  nkfile -p stack-a down

ps / logs / a shell are Docker's — nkfile keeps no runtime state of its own.
`)
}
