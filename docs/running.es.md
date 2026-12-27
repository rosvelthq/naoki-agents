# Cómo correrlo

Naoki está archivado y estas instrucciones pueden quedar desactualizadas. Cada nivel parte del anterior. Ejecuta todos los comandos desde la raíz del repositorio.

| Nivel | Qué ves | Qué necesitas |
|---|---|---|
| 1. La API | El servicio, la base de datos y la interfaz de desarrollo | Git, Go 1.25 o posterior, Node.js 20.17+ o 22.13+, Docker y Supabase CLI 2.108 o posterior |
| 2. Las sesiones | El agente trabajando sobre un repositorio | Además, una GitHub App y la clave de un modelo |
| 3. Las microVMs | Cada entorno en su propia máquina virtual | Además, un Linux con KVM |

## 1. La API

1. Copia la configuración y arranca Supabase.

   ```bash
   cp source/service/presentation/service/.env.example.yaml \
      source/service/presentation/service/.env
   supabase start
   supabase status -o env
   ```

2. Ajusta estos valores en el YAML de `.env` antes de arrancar la API.

   | Valor | Qué poner |
   |---|---|
   | `EXTERNALS.SUPABASE.PUBLISHABLE_KEY` | `PUBLISHABLE_KEY` de `supabase status` |
   | `EXTERNALS.SUPABASE.SECRET_KEY` | `SECRET_KEY` de `supabase status` |
   | `INTERNAL.ENVIRONMENT.PROVIDER` | `""`. Con Docker activado, el servicio necesita una GitHub App. |
   | `INTERNAL.AUTH.PASSWORD_LOGIN_ENABLED` | `"true"` |

3. Arranca la API.

   ```bash
   go run -C scripts/service/start . --minimal
   ```

4. En otra terminal, carga los datos de ejemplo y arranca el Workbench.

   ```bash
   go run -C scripts/service/seed . demo
   npm install --prefix source/service/presentation/service/workbench
   go run -C scripts/service/workbench .
   ```

   Abre `http://localhost:5173`. Arriba a la derecha, abre el menú **Anonymous**, elige **Authenticate** y luego **Password**.
   Usa `user1@example.com` como correo y contraseña y haz clic en **Sign in**. Después elige la organización **UOne** en ese mismo menú.

## 2. Las sesiones

1. Añade `"insecure-registries": ["127.0.0.1:11032"]` a la configuración de Docker Engine y reinicia Docker.

2. En `.env`, pon `docker` en `INTERNAL.ENVIRONMENT.PROVIDER` y `"true"` en `INTERNAL.SESSIONS.ENABLED`.
   Configura la clave de un proveedor y pon un modelo de ese proveedor, en formato `provider/model`,
   en `INTERNAL.SESSIONS.DEFAULT_MODEL` y `INTERNAL.LLM.DEFAULT_MODEL`.
   Completa `INTERNAL.SECRETS.PROJECT.KEY` para cifrar los secretos guardados.
   Genera `INTERNAL.ENVIRONMENT.SESSION_SECRET` con `openssl rand -hex 32`.

3. Configura la [GitHub App](source/service/presentation/service/configuration.md#github-app).
   Instala la App en GitHub y dale acceso al repositorio que quieres vincular.
   Para el [OAuth de usuario](source/service/presentation/service/configuration.md#github-oauth-user), completa los cuatro valores bajo `EXTERNALS.GITHUB.OAUTH`.
   Copia `CLIENT_ID` y `CLIENT_SECRET` de GitHub. Registra `http://localhost:5173/integrations/github/oauth/callback` en GitHub y usa esa misma URL en `REDIRECT_URL`.
   Genera `STATE_SECRET` con `openssl rand -hex 32`.

4. Detén la API del nivel 1 con `Ctrl+C` y arráncala de nuevo. El comando comprueba la configuración y levanta los servicios auxiliares, incluido el registro local.

   ```bash
   go run -C scripts/service/start .
   ```

5. Selecciona la organización **UOne** en el Workbench. Abre `/integrations/github/oauth` e inicia la autorización con **Connect GitHub**.
   Elige la instalación y el repositorio, selecciona **UOne Project** y pulsa **Link to project**.

6. Espera a que termine bien la compilación de la imagen del repositorio. Abre **UOne Tracker** dentro de **UOne Project** y pulsa **New session**.

## 3. Las microVMs

1. Prepara el nodo Linux con KVM según los [requisitos de la imagen del invitado](../source/metalnode/README.md#guest-owned-images-naoki_guest_disks1).
   Si la API se ejecuta en otra máquina, [configura `NAOKI_NODE_API_TOKENS_FILE`](../source/metalnode/README.md#api-auth) y establece `NAOKI_NODE_API_AUTH=required` antes de arrancar el nodo. Define `NAOKI_METALNODE_ADDR` para limitar la dirección de escucha.
   Desde la raíz del repositorio en Linux, con las variables de la guía exportadas, compila y arranca el nodo.

   ```bash
   go build -C source/metalnode -o "$PWD/nknode" .
   NAOKI_METALNODE_ROOTFS="$PWD/source/metalnode/rootfs" NAOKI_GUEST_DISKS=1 ./nknode serve
   ```

2. En el YAML de `.env`, cambia `INTERNAL.ENVIRONMENT.PROVIDER` a `microvm` y pon la URL del nodo en `INTERNAL.ENVIRONMENT.MICROVM.NODE_URL`.
   Si el nodo exige autenticación, pon el token de esta API en `INTERNAL.ENVIRONMENT.MICROVM.NODE_TOKEN`.

3. En `INTERNAL.OCI.REGISTRY`, pon la dirección de un registro OCI accesible desde la API y el nodo.
   Si ambos están en máquinas distintas, el nodo no puede usar el registro del nivel 2 en `127.0.0.1:11032`.
   Si el registro usa HTTPS, pon `INTERNAL.OCI.REGISTRY_PLAIN_HTTP` en `"0"`.
   Para compilar las imágenes en el nodo, pon `microvm` en `INTERNAL.OCI.IMAGE_BUILD_IMPL`.

4. Deja en marcha los servicios auxiliares del nivel 2, detén la API y arráncala con el nuevo YAML.

   ```bash
   go run -C scripts/service/start . --skip-preflight
   ```

## Antes de exponerlo a una red

- El nodo puede ejecutar comandos en sus máquinas virtuales. Por defecto escucha en `127.0.0.1:8090` sin autenticación. Con `NAOKI_NODE_API_AUTH=required` pasa a escuchar en `:8090` en todas las interfaces. Define `NAOKI_METALNODE_ADDR` para limitar la dirección de escucha.
- El registro de imágenes local no pide clave. Por eso también escucha solo en la propia máquina.
- Los flujos autónomos vienen apagados. Encendidos, pueden abrir pull requests por su cuenta.

## Qué se probó antes de publicarlo

En diciembre de 2026 probamos el nivel 1 desde una copia limpia y comprobamos que funcionaban la base de datos, la API, el Workbench y el inicio de sesión. Para el nivel 3 ejecutamos un proyecto de Vite en una microVM y accedimos a él a través del proxy. En producción ejecutamos las sesiones en microVM. No repetimos la configuración con Docker del nivel 2 desde esta copia.
