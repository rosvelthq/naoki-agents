package environmentlab

const environmentBackendNaokifile = `COMPILER: "1.0"
TAG: nsb-environment-backend-v1
IMAGE:
  NAME: naoki/environment-backend
  BASE: alpine:3.20
  WORKDIR: /workspace/repo
  PORTS:
    - "17002:8081"
  CMD: ["sh"]
  BUILD:
    - RUN: apk add --no-cache bash git nodejs npm docker-cli
WORKFLOWS:
  ENVIRONMENT:
    CPU: "2"
    MEMORY: "2Gi"
    TIMEOUT: "30m"
    VARIABLES:
      SUPABASE_URL: "http://host.docker.internal:54321"
      SUPABASE_ANON_KEY: "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJpc3MiOiJzdXBhYmFzZS1kZW1vIiwicm9sZSI6ImFub24iLCJleHAiOjE5ODM4MTI5OTZ9.CRXP1A7WOeoJeXxjNni43kdQwgnWNReilDMblYTn_I0"
  SCRIPTS:
    SETUP:
      - RUN: npm install --prefix api
    RUN:
      - RUN: node api/server.js
    CHECK:
      - RUN: node -e "require('http').get('http://127.0.0.1:'+(process.env.PORT||8081)+'/api/health',r=>process.exit(r.statusCode===200?0:1)).on('error',()=>process.exit(1))"`

const environmentWorkerNaokifile = `COMPILER: "1.0"
TAG: nsb-environment-worker-v1
IMAGE:
  NAME: naoki/environment-worker
  BASE: alpine:3.20
  WORKDIR: /workspace/repo
  PORTS:
    - "17003:8082"
  CMD: ["sh"]
  BUILD:
    - RUN: apk add --no-cache bash git nodejs npm
WORKFLOWS:
  ENVIRONMENT:
    CPU: "1"
    MEMORY: "512Mi"
    TIMEOUT: "15m"
  SCRIPTS:
    SETUP:
      - RUN: npm install --prefix worker
    RUN:
      - RUN: node worker/server.js
    CHECK:
      - RUN: node -e "require('http').get('http://127.0.0.1:'+(process.env.PORT||8082)+'/worker/health',r=>process.exit(r.statusCode===200?0:1)).on('error',()=>process.exit(1))"`

const environmentFrontendNaokifile = `COMPILER: "1.0"
TAG: nsb-environment-frontend-v1
IMAGE:
  NAME: naoki/environment-frontend
  BASE: alpine:3.20
  WORKDIR: /workspace/repo
  PORTS:
    - "17001:8080"
  CMD: ["sh"]
  BUILD:
    - RUN: apk add --no-cache bash git nodejs npm
WORKFLOWS:
  ENVIRONMENT:
    CPU: "1"
    MEMORY: "512Mi"
    TIMEOUT: "15m"
  SCRIPTS:
    SETUP:
      - RUN: npm install --prefix web
    RUN:
      - RUN: node web/server.js
    CHECK:
      - RUN: node -e "require('http').get('http://127.0.0.1:'+(process.env.PORT||8080)+'/',r=>process.exit(r.statusCode===200?0:1)).on('error',()=>process.exit(1))"`
