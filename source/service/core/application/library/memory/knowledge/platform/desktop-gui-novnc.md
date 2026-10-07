---
key: recipe/desktop-gui-novnc
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile, assistant]
tags: [desktop, gui, tkinter, novnc, vnc, xvfb, python, non-http]
evidence: [matrix-python-tk-desktop]
---
# Desktop GUI app (Tk/GTK/Qt): virtual display + x11vnc + noVNC served on $PORT

Applies when the project is not a web server but opens a window (tkinter, PyQt, GTK, SDL) and the preview must be browser-visible. Run a virtual X display, expose it over VNC and put noVNC (websockify) on the preview port. Working, whole thing (debian:bookworm-slim, PORTS ["8080"], DISPLAY ":0"):
```
BUILD:
  - RUN: "apt-get update && apt-get install -y --no-install-recommends curl python3 python3-tk python-is-python3 xvfb xfonts-base openbox x11vnc novnc websockify && rm -rf /var/lib/apt/lists/*"
  - RUN: "echo '<!DOCTYPE html><html><head><meta http-equiv=\"refresh\" content=\"0; url=vnc.html?autoconnect=1&resize=scale\"></head><body></body></html>' > /usr/share/novnc/index.html"
VERIFY: [python3 -c 'import tkinter', test -f /usr/share/novnc/index.html]
WORKFLOWS:
  ENVIRONMENT: { VARIABLES: { DISPLAY: ":0" } }
  SCRIPTS:
    SETUP: [{RUN: "python -m py_compile app.py"}]
    RUN:
      - RUN: "Xvfb :0 -screen 0 1024x768x16 & sleep 1; openbox & python app.py & x11vnc -display :0 -rfbport 5900 -nopw -forever -shared & sleep 1; exec websockify --web /usr/share/novnc 0.0.0.0:$PORT localhost:5900"
```
Key points: websockify is the foreground (`exec`) process on 0.0.0.0:$PORT; the redirecting index.html makes the preview open straight into the live desktop; a window manager (openbox) gives the app a proper window; install the toolkit package the app imports (python3-tk) and probe the import in VERIFY. The app's own file is the entry in the background `python app.py &`.
Verify: smoke sees $PORT listening; the preview shows the app's window.
