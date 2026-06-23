# Personalizaciones del fork (ariadna)

Este es un fork de `mattermost-plugin-agents` adaptado para el despliegue de **Ariadna**
(asistente RAG del corpus Proxy) sobre **DeepSeek vía Bifrost**. Todas las desviaciones
respecto a upstream van marcadas en el código con el comentario `[ariadna-fork]`, de modo
que `grep -rn "ariadna-fork"` lista la superficie completa del fork en cualquier momento.

Versión base: upstream v2.0.5 → fork `2.0.5+ariadna.1` (ver `plugin.json`).

---

## 1. Timestamp date-only (maximizar prefix-cache de DeepSeek)

**Qué:** el contexto del system prompt lleva la fecha con resolución **de día**, no de
segundos.

**Por qué:** upstream formatea la hora con RFC1123 (incluye `HH:MM:SS`). Como ese string
forma parte del prefijo del system prompt, cambia en cada petición y **rompe el
prefix-caching de DeepSeek** → cache miss garantizado cada turno (coste y latencia). Con
resolución de día el prefijo se mantiene estable dentro de la jornada y el histórico de la
conversación sí cachea.

**Dónde:**
- `llm/context.go` (`NewContext`) — formato `"Monday, 02 Jan 2006 MST"`.
- `llmcontext/llm_context.go` — mismo formato al resolver la timezone del usuario.

Relacionado: el plugin upstream inyecta `{{.Time}}` con segundos en el system prompt, lo que
de por sí rompe la caché (ver notas de proyecto). Este cambio neutraliza esa fuente de
cache-miss en la parte del prompt que controlamos.

---

## 2. El `Purpose` del canal fija el proyecto por defecto (selector de scope)

**Qué:** el `Purpose` de cada canal de Mattermost contiene el **slug de proyecto** de
Ariadna sobre el que trabaja ese canal. Se inyecta al system prompt como **directiva
determinista** para que el modelo lo pase tal cual en el argumento `project` de las tools
MCP (`search_corpus`, `get_wiki_page`). Si el canal no tiene `Purpose`, no se inyecta nada y
el modelo busca en **todos** los proyectos (`project=None`).

**Por qué:** Ariadna es multi-proyecto (un MCP, varios corpus aislados por `project_id`). El
canal es el selector natural de scope: cada canal se dedica a un proyecto y el usuario no
tiene que repetirlo. Inyectar el slug como directiva (en vez de prosa libre) evita que el
modelo tenga que adivinar el slug o gastar una llamada a `list_projects` en cada turno.

**Convención:** pon en `Purpose` el slug exacto del proyecto (ej. `proxy`). Si no es un slug
válido, la directiva le dice al modelo que resuelva con `list_projects` en vez de inventar.

**Dónde:** `prompts/standard_personality_without_locale.tmpl` (final del bloque de canal).

**Detalle de diseño:** la inyección va **al final** del system prompt a propósito. Así el
boilerplate invariante de arriba sigue siendo un prefijo compartido y cacheable entre
canales; y como el `Purpose` es constante por canal, tampoco rompe la caché del histórico
dentro del mismo canal. (Coherente con la personalización #1.) El system prompt del bot
(ver `docs/ariadna_system_prompt.md` en el repo Ariadna) explica al modelo cómo interpretar
esta directiva y el default `project=None`.

---

## 3. Filtro de bloque `<think>` inline (DeepSeek vía Bifrost)

**Qué:** un bloque `<think>…</think>` **al inicio** del content stream se enruta al buffer
de reasoning (desplegable "Thinking") en vez de renderizarse como texto en el cuerpo del
mensaje.

**Por qué:** algunos modelos de razonamiento (DeepSeek surfaced vía Bifrost) emiten su
cadena de pensamiento inline en `Delta.Content` como `<think>…</think>` en lugar de usar el
campo `reasoning` dedicado. Sin tratamiento, esas etiquetas salen tal cual en el post.

**Dónde:**
- `bifrost/think_filter.go` — el filtro como pieza aislada (`thinkFilter`), robusto a tags
  partidos entre chunks del stream. Con tests en `bifrost/think_filter_test.go`.
- `bifrost/bifrost.go` — cableado en `streamChat`: el content pasa por `thinkF.feed()` y, al
  final del stream, `thinkF.flush()` drena lo retenido.

**Acotaciones de diseño (importantes):**
- Solo se trata un bloque **inicial**. Un `<think>` escrito a mitad de respuesta (p. ej. si
  el bot explica esta misma feature en un canal que habla del propio bot) se preserva como
  texto.
- Se aplica **solo a `streamChat`** (Chat Completions, la ruta de DeepSeek). **No** a
  `streamResponses` (Responses API), que entrega el razonamiento por eventos propios
  (`ReasoningSummaryTextDelta`) y lleva tracking de posiciones UTF-16 para citas; meter el
  filtro ahí solo añadiría riesgo.
- El filtro solo actúa si DeepSeek emite `<think>`, lo cual requiere **Reasoning enabled**
  en la config del bot. Sin reasoning, no hay nada que filtrar.

---

## 4. Service type "DeepSeek" preconfigurado

**Qué:** nuevo tipo de servicio **DeepSeek** en el System Console, que internamente usa el
provider OpenAI con la base URL `https://api.deepseek.com` ya prerrellenada. El admin solo
mete API key y modelo (`deepseek-v4-pro` / `deepseek-v4-flash`).

**Por qué:** DeepSeek es OpenAI-compatible; antes había que elegir "OpenAI Compatible" y
teclear la URL a mano. Esto lo deja como preset de un clic.

**Dónde (3 capas):**
- `llm/service_types.go` — constante `ServiceTypeDeepSeek = "deepseek"`.
- `bifrost/config.go`:
  - `MapServiceTypeToProvider` → `schemas.OpenAI` (igual que `openaicompatible`).
  - `deepSeekBaseURL` + `resolveBaseURL(...)`: aplica la base URL por defecto cuando el admin
    la deja en blanco, y la normaliza (strip de `/v1`). Custom URL se respeta.
  - `IsSupported` incluye el nuevo tipo.
  - Test: `TestResolveBaseURL` en `bifrost/config_test.go`.
- `webapp/src/components/system_console/service.tsx` — opción en el dropdown, display name,
  tratado como tipo OpenAI-compatible (`isOpenAIType`, `supportsModelFetching`) y prefill de
  la base URL al seleccionar el tipo.

**Nota:** `deepseek-chat` / `deepseek-reasoner` se deprecan el 2026-07-24; usar los `v4`.

---

## Build / empaquetado

Para instalar vía **System Console → Plugins → Upload/Update Plugin**, el reverse proxy
(nginx) puede rechazar bundles grandes con `413 Request Entity Too Large`. El bundle de
todas las plataformas pesa ~107 MB.

**Compilar solo para la plataforma del server (linux-amd64)** reduce el bundle a ~23 MB:

```bash
# Limpiar binarios de otras plataformas que arrastraría el bundle
rm -f server/dist/plugin-*
# Build single-platform (DEFAULT_GOOS-DEFAULT_GOARCH = linux-amd64 en host linux/amd64)
make dist MM_SERVICESETTINGS_ENABLEDEVELOPER=1
```

El binario mantiene el strip de símbolos (`-ldflags="-s -w"`) y el webapp queda minificado
(la ruta de debug del webapp depende de `MM_DEBUG`, no de `MM_SERVICESETTINGS_ENABLEDEVELOPER`).

`plugin.json` sigue declarando las 5 plataformas en `executables`, pero el bundle solo lleva
`plugin-linux-amd64`. En un server linux-amd64 (Hetzner) funciona; no sería instalable en
macOS/Windows/arm64.
