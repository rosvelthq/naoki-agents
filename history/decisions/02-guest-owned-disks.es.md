# 02. Cada máquina prepara su propio disco

- **Estado:** adoptada. En producción desde finales de octubre de 2026, con el camino anterior disponible para volver atrás.
- **Período:** octubre de 2026

## Contexto

Cada entorno corría en una microVM de Firecracker, en un nodo compartido. El nodo preparaba los discos: extraía imágenes, reparaba sistemas de archivos y montaba volúmenes con datos de usuarios. Así, el kernel del nodo leía estructuras que un usuario podía manipular.

El primer arreglo llevó ese trabajo a una máquina auxiliar descartable. El nodo quedó aislado, pero cada operación pagaba el arranque de otra máquina, la copia de datos y la espera de un turno. En el nodo, un arranque con todo ya descargado tardaba 28 segundos.

## Decisión

Con `NAOKI_GUEST_DISKS=1`, solo el kernel de la máquina invitada interpreta los sistemas de archivos de los usuarios. El nodo trata los discos como archivos opacos. Si se desactiva esa opción, `NAOKI_DISK_HELPER=1` selecciona la máquina auxiliar. Con ambas opciones desactivadas, el nodo prepara los discos.

La máquina que importa una imagen prepara su disco y deja una plantilla reutilizable. La que construye una imagen, la exporta. Las dos arrancan desde un initramfs pequeño y hablan con el nodo por vsock.

## Alternativas

- **Seguir con la máquina auxiliar.** El mismo aislamiento, con más piezas y un costo alto por arranque.
- **Preparar las plantillas en un proceso confinado del nodo.** Era lo que recomendaba la revisión del diseño. Se descartó porque el kernel del nodo seguiría leyendo archivos de usuarios.

## Resultado

Medido en el nodo x86, en una instancia aislada, con un proyecto real de Vite. La construcción incluye verificar y publicar.

| Versión | Construcción completa | Arranque con todo descargado |
|---|---|---|
| Máquina auxiliar | 290 a 580 s | 28 s |
| Primera versión | 20,3 s | 1,8 a 2,9 s |
| Versión final | 7,6 a 9,2 s | 0,5 s |

Son tiempos del nodo, no de lo que espera una persona. A través de la API, dos arranques de un proyecto real tardaron 42 y 47 segundos hasta quedar listos para usar.

## Consecuencias

- El límite más fuerte también fue el más rápido, porque quitó trabajo.
- La complejidad pasó al initramfs, al protocolo por vsock y al ciclo de vida de las plantillas.
- Las capas de las imágenes se extraen y validan dentro de la máquina invitada.
