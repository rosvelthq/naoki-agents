---
key: faq/faq-preview-port-and-bind
scope: PLATFORM
kind: FAQ
nature: STATIC
audience: [naokifile]
tags: [port, binding, preview, 0.0.0.0, ports]
evidence: [matrix-go-api, matrix-vite-react, matrix-django, matrix-rails]
---
# Which port and address: use the project's own port in IMAGE.PORTS, bind 0.0.0.0, follow $PORT

1. Take the port from the project's evidence (scripts, config, Dockerfile EXPOSE, README) and declare it as the first IMAGE.PORTS entry. Seen defaults that worked: Rails/Next 3000, Vite 5173, Django/FastAPI/Laravel 8000, Go sample 3001, Phoenix/Express 4000, Spring/Ktor/static 8080.
2. Make RUN listen on 0.0.0.0 and on $PORT (the platform exports the first IMAGE.PORTS port as PORT). Cheat sheet of what worked:
- Rails: `bin/rails server -b 0.0.0.0 -p $PORT`
- Next: `next dev -H 0.0.0.0 -p $PORT`; Vite: `--host 0.0.0.0 --port $PORT`
- Django: `python manage.py runserver 0.0.0.0:$PORT`
- FastAPI: `uvicorn app.main:app --host 0.0.0.0 --port $PORT`
- Laravel: `php artisan serve --host 0.0.0.0 --port $PORT`
- Spring Boot: `--server.port=$PORT --server.address=0.0.0.0`
- Go/Express: the app reads env PORT (set `PORT` in WORKFLOWS.ENVIRONMENT when the repo does)
- Phoenix: dev.exs ip {0,0,0,0}; runtime.exs PORT
- Static: `python3 -m http.server --bind 0.0.0.0 $PORT`
3. When a flag is not available, an env var the framework reads is the fallback (SERVER_ADDRESS, PORT, HOST).
4. ENVIRONMENT values are literal text, so `${PORT:-3000}` works inside RUN commands (shell) but not as a VARIABLES value.
5. No HTTP interface? Do not fake a server: use the desktop (noVNC) or terminal (ttyd) recipes.
