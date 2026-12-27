<div align="center">
  <img src="docs/media/appicon.svg" alt="lich" width="88" height="88" />
  <h1>lich</h1>
  <p><a href="README.md">English</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <strong>Español</strong> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.ru.md">Русский</a></p>
  <p>
    <a href="https://github.com/lichdotdev/lich/releases"><img alt="Release" src="https://img.shields.io/github/v/release/lichdotdev/lich?color=4285F4&label=release" /></a>
    <img alt="Platform" src="https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Windows-333" />
    <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-AGPL--3.0-blue" /></a>
    <a href="https://github.com/sponsors/omartelo"><img alt="Sponsor" src="https://img.shields.io/github/sponsors/omartelo?color=ea4aaa&logo=githubsponsors&label=sponsors" /></a>
  </p>
  <p>
    <strong>El entorno de desarrollo agéntico.</strong><br/>
    Claude Code, Codex, opencode y cinco agentes de código más en paralelo, un git worktree por sesión, en un chat o en una terminal, con un editor, el diff y el pull request en una sola ventana.
  </p>
  <h3><a href="#instalación">Descargar lich</a> · <a href="https://lichdotdev.github.io/lich/index.es.html">lichdotdev.github.io/lich</a></h3>
  <picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/chat-light.gif" /><img src="docs/media/window/chat-dark.gif" alt="Una sesión de chat en marcha: la tarea escrita en un chat nuevo, las llamadas a herramientas del agente plegándose en una línea, sus ediciones listadas con su número de líneas y el panel Revisión llenándose con el diff" width="1000" /></picture>
  <!-- sponsor-logos: company logos go here, between the screenshot and Features -->
</div>

## Funciones

<table>
<tr>
<td width="50%" valign="middle">

### Chatea con el agente

Cada sesión es un chat: las llamadas a herramientas se pliegan en una línea, cada edición es una línea que abres en su diff, y un permiso o una pregunta espera un clic o una tecla. Escribe `/` para los comandos del agente, `@` para un archivo, `!` para una línea de shell. ¿Prefieres la TUI de la CLI? El interruptor **GUI | TUI** lleva la misma conversación a la terminal y de vuelta.

</td>
<td width="50%"><picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/waiting-light.webp" /><img src="docs/media/window/waiting-dark.webp" alt="Un chat cuyo agente espera permiso para ejecutar un comando, con Permitir y Denegar, y el archivo que acaba de escribir abierto en el panel Revisión" width="100%" /></picture></td>
</tr>
<tr>
<td width="50%" valign="middle">

### Un editor que conoce tu código

Abre cualquier archivo en todo el escenario. Los errores, el autocompletado, la documentación e ir a la definición vienen del servidor de lenguaje de tu `PATH`, la línea bajo el cursor dice quién la cambió por última vez, y el modo Vim ejecuta Neovim con tu configuración.

</td>
<td width="50%"><picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/editor-light.gif" /><img src="docs/media/window/editor-dark.gif" alt="El editor con gopls subrayando una errata y su diagnóstico en un tooltip" width="100%" /></picture></td>
</tr>
<tr>
<td width="50%" valign="middle">

### Un worktree por tarea, con el diff al lado

Crea una sesión a partir de cualquier rama base y lich le copia tus archivos `.env` y le asigna un puerto libre para el servidor de desarrollo. Lee lo que cambió el agente junto a su chat, comenta las líneas que necesitan retoque y devuelve todas las notas como un solo prompt.

</td>
<td width="50%"><picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/review-light.webp" /><img src="docs/media/window/review-dark.webp" alt="Un chat con sus archivos editados y un diff en línea, y el panel Revisión con todos los cambios del worktree" width="100%" /></picture></td>
</tr>
<tr>
<td width="50%" valign="middle">

### Instala e inicia sesión desde la Bienvenida

La primera vez que lo abres, lich instala los agentes que elijas con el instalador de cada fabricante e inicia sesión en cada uno. lich no tiene cuenta ni clave de API.

</td>
<td width="50%"><picture><source media="(prefers-color-scheme: light)" srcset="docs/media/window/welcome-light.webp" /><img src="docs/media/window/welcome-dark.webp" alt="La Bienvenida: cada agente como un libro con Instalar o Iniciar sesión" width="100%" /></picture></td>
</tr>
</table>

Y además:

- **Pull requests sin el navegador.** Consulta, revisa inline y fusiona los pull requests de GitHub y los merge requests de GitLab en Pulls, y pídele al agente de la rama que escriba uno.
- **Un navegador que maneja el agente.** Abre una página junto a la sesión, y tú señalas lo que está mal, dibujas encima y dejas notas que lee de vuelta como un solo prompt.
- **Sesiones que delegan.** Un agente le pasa una tarea a otra sesión y recibe la respuesta; un subagente tiene una tarjeta en la barra lateral. Lo mismo funciona desde tu shell con el comando `lich` ([docs](docs/cli.md)).
- **Entérate cuando te necesitan.** La tarjeta de una sesión se pone ámbar en cuanto su agente te espera, con una notificación de escritorio que la nombra.
- **Distribuciones.** Pon varias sesiones en una misma vista y lich elige la cuadrícula según cuántas haya y el espacio que tenga la ventana.
- **Tus servidores de desarrollo en la barra lateral.** Guarda lo que un proyecto mantiene en marcha y arráncalo o detenlo con un clic.
- **Tu plan a la vista.** Contexto, caché del prompt, costo y lo que te queda del plan, con un perfil para cada cuenta con la que inicias sesión.
- **Encuentra lo que sea.** `Ctrl`/`Cmd`+`P` te lleva a una sesión por su nombre o por algo que se dijo en ella, y retoma conversaciones que empezaste fuera de lich.
- **Agentes en sandbox.** Deja que un agente se salte las confirmaciones de permisos dentro de un sandbox que no ve tus claves, tus credenciales ni tus otros repositorios ([límites](docs/ceilings.md)).
- **Hazlo tuyo.** Prueba un tema del catálogo en toda la ventana antes de quedártelo, o escribe uno en JSON ([docs](docs/themes.md)); añade la pantalla que le falta a lich con una [extensión](docs/extensions.md).

## Instalación

```bash
curl -fsSL https://raw.githubusercontent.com/lichdotdev/lich/main/install.sh | sh
```

Una sola línea: detecta tu distro, verifica la descarga e instala lich con tu gestor de paquetes.

| Plataforma | Cómo obtenerlo |
| --- | --- |
| **Linux** | el `install.sh` de arriba, o AUR [`lich-bin`](https://aur.archlinux.org/packages/lich-bin) (`yay -S lich-bin`). Necesita `zenity` y glibc 2.34 o posterior (Debian 12, Ubuntu 22.04, RHEL 9 y posteriores). |
| **macOS** | `brew install --cask lichdotdev/tap/lich` |
| **Windows** | instalador o zip portable de [Releases](https://github.com/lichdotdev/lich/releases), o `scoop install https://github.com/lichdotdev/lich/releases/latest/download/lich.json` |

Los binarios de macOS y Windows todavía no están firmados, así que Gatekeeper y
SmartScreen avisan al descargar desde Releases; Homebrew evita el aviso de
Gatekeeper. Los paquetes manuales por distro, el tarball de Linux, cómo quitar la
marca de cuarentena y cómo actualizar desde la fórmula antigua de Homebrew están
en [INSTALL.md](INSTALL.md).

## Primeros pasos

1. **Abre un proyecto.** El `+` de la barra de pestañas lista lo que cerraste
   hace poco y abre un selector de carpetas. Apúntalo a un repositorio git.
2. **Elige tu agente.** La primera vez que lo abres, lista los agentes que
   encontró en tu máquina. En Ajustes › Proveedores defines el predeterminado y
   la ruta de cada binario.
3. **Inicia una sesión.** *Nueva* abre tu agente en el proyecto como chat,
   o en su terminal si Ajustes › Proveedores lo indica. El `+` del encabezado de
   un checkout abre cualquier agente, o una terminal sin agente, en ese checkout.
4. **Dale un worktree** *(opcional)*. Créalo a partir de cualquier rama base y
   lich abre una sesión nueva en él.

## Compatibilidad por proveedor

Todos los agentes corren en una terminal, y también como chat;
cada uno reanuda su conversación, funciona en el sandbox y llega a tus otras
sesiones. Lo que cambia de uno a
otro es lo que lich puede *leer* de él, porque cada CLI deja escrito algo
distinto.

<details>
<summary>Ver qué admite cada agente</summary>

| Lo que obtienes | Claude Code | Codex | Antigravity | opencode | oh-my-pi | Crush | Cursor CLI | Kiro CLI |
| --- | :-: | :-: | :-: | :-: | :-: | :-: | :-: | :-: |
| Instalarlo desde la bienvenida, o desde Ajustes › Proveedores aquí o en un servidor | sí | sí | sí | sí; no en Windows | sí | con npm, o Homebrew en macOS | sí | Linux y macOS |
| Iniciar sesión desde la bienvenida | sí | sí | en una terminal, con un proyecto abierto | en una terminal, con un proyecto abierto | en una terminal, con un proyecto abierto | no, en su primera ejecución | en una terminal, con un proyecto abierto; no en macOS | en una terminal, con un proyecto abierto; solo Linux |
| Iniciar sesión en un servidor de lich, desde su ámbito en Ajustes | sí | sí, con un código de dispositivo | en una terminal allí | en una terminal allí; no un proveedor cuyo inicio de sesión vuelve a localhost | en una terminal allí; no un proveedor cuyo inicio de sesión vuelve a localhost | no, en su primera ejecución allí; sin verificar | en una terminal allí | en una terminal allí, con un código de dispositivo |
| Ventana de contexto en el pie de ventana | sí | sí | sí | no | no | no | no | sí |
| Un agente que pasa una tarea a una sesión con más de 200k tokens de contexto se entera de que una sesión nueva costaría menos | sí | sí | sí | no | no | no | no | sí |
| Cuánto del último turno salió de la caché de prompts, en el pie de ventana | sí | sí | sí | en el tooltip del costo | en el tooltip del costo | no | no | no |
| Cuántos tokens ha releído la sesión de la caché de prompts en todas sus llamadas, en el tooltip de contexto | sí | no | no | no | no | no | no | no |
| El tooltip de la tarjeta nombra el modelo en uso, y con cuál se abrió si cambió | sí | sí | sí | no | no | no | no | sí |
| Costo en el pie de ventana | sí | sí | sí | sí | sí | sí | no | créditos |
| Tokens guardados en el historial de uso de lich, día a día | sí; en un chat, solo con el costo oculto | sí | no | no | sí | no | no | no |
| Costo por día, proyecto, modelo y bot en la pantalla Uso | sí | sí | sí | sí | sí | sí | no | no |
| Una conversación bifurcada dentro de la propia terminal del agente cobra una sola vez el historial que copia | sí, salvo cuando el costo es el que midió el propio Claude Code | no | sin verificar | sí | sí, salvo un turno guardado sin id de respuesta | no se puede bifurcar | sin lectura de costo | sin lectura de costo |
| Cuánto queda de tu plan | sí | sí | sí | solo OpenCode Go | no | no | sí | no |
| En un chat, un aviso en el cuadro de mensaje dice cuánto llevas del límite de tu plan cuando pasa del 80%, con un enlace al uso del plan | sí | sí | sí | solo OpenCode Go | no | no | sin verificar | no |
| En un canal, la tarjeta de un miembro muestra cuánto de su contexto está en uso allí | sí | sí | sí | no | no | no | no | sí |
| En un canal, pasado el 80% del límite de un plan, una línea sobre el cuadro de mensaje, una por cuenta, y la tarjeta del miembro lo avisan | sí | sí | en el perfil Personal | solo OpenCode Go, en el perfil Personal | no | no | en el perfil Personal | no |
| Un chat que abres después de iniciar lich muestra su conversación antes de que arranque su agente | sí | cuando arranca el agente | cuando arranca el agente | cuando arranca el agente | cuando arranca el agente | cuando arranca el agente | cuando arranca el agente | cuando arranca el agente |
| En el chat, volver a uno de tus mensajes, editarlo y seguir desde ahí | sí; también puede revertir los archivos que las herramientas de edición de Claude Code cambiaron desde entonces, no lo que cambió un comando | no | no | no | no | no | no | no |
| Lo que has gastado más allá de tu plan y su tope, en el tooltip de uso | sí | no | no | no | no | no | no | no |
| Usar un restablecimiento de límite que da tu plan, desde el panel del perfil en la barra lateral | sí | no | no | no | no | no | no | no |
| Los restablecimientos a demanda que tiene tu cuenta, en el tooltip de uso | no | sí | no | no | no | no | no | no |
| Un turno que el límite de uso de tu plan detuvo se reanuda cuando el límite se restablece | sí | sí | no | sus propios reintentos | sus propios reintentos | no | no | no |
| Si lich se cierra o falla a mitad de un turno, la sesión lo indica y Continuar lo retoma | sí | sí | sí | sí | sí | desde Crush 0.99.0 | sí | sí |
| La tarjeta marca una sesión cuyo agente dejó trabajo en segundo plano | en el chat | no | no | no | aparece trabajando, en una terminal | no | aparece trabajando, en el chat | no |
| Si otro de tus perfiles aún tiene cuota, un aviso ofrece continuar allí al momento | sí | sí | no | no | no | no | no | no |
| Al traspasar su trabajo, un agente puede sugerir uno de tus perfiles para su sucesora, y un aviso te deja decidir si moverla | sí | sí | sí | no | sí | no | Linux y Windows | solo Linux |
| Las sesiones de canal y las rutinas de un bot corren en el login de su chat y lo siguen cuando mueves el chat; el selector de agente lista cada login | sí | sí | sí | nace en ese login, pero su chat no puede pasar a otro | sí | no | sí | sí |
| Cuando el chat de un bot llega a su límite de uso y otro login tiene cuota, un aviso ofrece mover al bot, sus sesiones de canal y sus rutinas allí | sí | sí | no | no | no | no | no | no |
| Un bot sube al principio de la lista Bots cuando trabaja | sí | sí | sí | sí | sí | desde Crush 0.99.0 | sí | sí |
| Spinner mientras corre un turno, anillo cuando termina | sí | sí | sí | sí | sí | desde Crush 0.99.0 | sí | sí |
| La tarjeta toma el nombre de la conversación | sí | por tu primer prompt | por tu primer prompt | sí | sí, desde el segundo turno | cuando termina el primer turno, desde Crush 0.99.0 | sí, cuando termina el primer turno | por tu primer prompt, cuando termina el primer turno |
| Escribir el mensaje de commit desde la pantalla Cambios con el agente de la sesión | sí | sí | no | sí | sí | no | no | no |
| Que el agente de la sesión escriba el título y la descripción de una pull request desde la pantalla Cambios | sí | sí | no | sí | sí | no | no | no |
| Un pull request que abre el agente aparece en su tarjeta al terminar el turno | sí | sí | sí | sí | sí | desde Crush 0.99.0; en versiones anteriores, cuando la ventana recupera el foco | sí | sí |
| Una tarea que le das a un agente vuelve sola cuando termina su turno | sí | sí | sí | sí | sí | desde Crush 0.99.0; en versiones anteriores, responde con reply_to_session | en el chat; en una terminal responde con reply_to_session | sí |
| La rutina de un bot que no encontró nada termina en silencio, con la herramienta routine_quiet de lich o con una última línea [[quiet]] | sí | sí | sí | sí | sí | desde Crush 0.99.0; antes, una ejecución cuenta como fallida a las 3 horas | en el chat; en una terminal solo con routine_quiet | sí |
| La rutina de un bot cuyo turno terminó en error cuenta como fallida, con el motivo que dio el agente, y cinco seguidas pausan el bot | sí | en el chat; en una terminal solo el límite de uso, sin el motivo | en el chat; en una terminal aparece como terminada | en el chat; en una terminal aparece como terminada | en el chat; en una terminal aparece como terminada | en el chat; en una terminal aparece como terminada | en el chat; en una terminal aparece como terminada | en el chat; en una terminal aparece como terminada |
| Un bot sin sesión iniciada se pausa con la primera rutina que falla, y uno que llegó al límite de uso del plan espera a que se renueve | sí | el límite, sí; el inicio de sesión, en el chat | el inicio de sesión, en el chat, sin verificar; el límite solo cuenta como fallo | el inicio de sesión, en el chat, sin verificar; el límite solo cuenta como fallo | el inicio de sesión, en el chat, sin verificar; el límite solo cuenta como fallo | el inicio de sesión, en el chat, sin verificar; el límite solo cuenta como fallo | el inicio de sesión, en el chat, sin verificar; el límite solo cuenta como fallo | el inicio de sesión, en el chat, sin verificar; el límite solo cuenta como fallo |
| Las rutinas de un bot se pausan hasta la medianoche cuando gasta el límite diario que fijaste | en tokens; en un chat con el costo visible, en dólares | en tokens | en dólares, con el costo visible | en dólares, con el costo visible | en tokens | en dólares, con el costo visible | no, solo un número de ejecuciones | no, solo un número de ejecuciones |
| Elegir el agente, el modelo y el esfuerzo con los que trabaja un bot, y un modelo y un esfuerzo para cada una de sus rutinas | sí | sí | sí | solo el modelo | sí | no, usa su propia configuración por defecto | solo el modelo; el esfuerzo va en el nombre del modelo | sí |
| Cambiar el modelo o el esfuerzo de un bot sin perder su conversación; un bot en su terminal se rechaza | sí | sí; el modelo o el esfuerzo vale desde tu próximo mensaje | sí | solo el modelo | sí | no, usa su propia configuración por defecto | sin verificar | sí, sin esfuerzo, y el modelo solo entre turnos |
| Servidores MCP de la biblioteca de lich activados solo para un bot (pestaña Bot › ⚙), en su chat, sus asientos de canal y sus sesiones de rutina | sí | sí | solo en el chat | sí | solo en el chat | sí, salvo en Windows | solo en el chat | sí |
| Interruptores de git de un bot (pestaña Bot › ⚙): subir ramas, subir etiquetas y fusionar pull requests, si los apagas, se rechazan en su chat, sus asientos de canal, sus sesiones de rutina y las sesiones que abren sus agentes | sí | sí | sí | sí | sí | sí | en una terminal, donde Claude Code tiene lich-plugin | sí |
| En un canal, si un miembro no publica nada, su mensaje final se publica allí por él, salvo que termine con [[quiet]] | sí | sí | sí | sí | sí | desde Crush 0.99.0; antes, publica con channel_post y se le despierta como mucho una vez cada 10 minutos | en el chat; en una terminal publica con channel_post | sí |
| En un canal, un miembro que trabaja muestra el paso en el que está y las sesiones que abrió | sí | sí | sí | sí | sí | desde Crush 0.99.0 | el paso; las sesiones que abrió solo en una terminal | sí |
| En un canal, un miembro, o una sesión que abrió, que te espera lo muestra: un punto ámbar en el rostro del miembro y Esperándote en Trabajo | sí | sí | en un chat | sí | en un chat | desde Crush 0.99.0 | en un chat | en un chat |
| La campana dice qué pide una sesión que espera; un bot que te espera desde un mensaje muestra su primera línea, en todos los agentes | sí | en un chat; en una terminal, el nombre de la herramienta | en un chat | en un chat; en una terminal, el nombre de la herramienta | en un chat | en un chat; en una terminal, el nombre de la herramienta, desde Crush 0.99.0 | en un chat | en un chat |
| En un canal, los archivos que cambió el turno de un miembro quedan bajo su último mensaje, cada uno con su diff | en un chat | en un chat | en un chat | en un chat | en un chat | en un chat | en un chat | en un chat |
| En un canal, respondes allí el permiso, la pregunta o el plan de un miembro, y detienes su turno desde su tarjeta; en la terminal, la línea de espera abre su sesión | en el chat | en el chat | en el chat | en el chat | en el chat | en el chat | en el chat | en el chat |
| En un canal, un miembro que solo lee queda fuera de la conversación, solo en su rostro en el riel, hasta que hace otra cosa | sí | no, entra en su primera lectura: Codex lee por la shell | sí en una terminal; en un chat, sin verificar | sí en una terminal; en un chat, sin verificar | sí en una terminal; en un chat, sin verificar | en un chat; en una terminal desde Crush 0.99.0, entra en su primera lectura de archivo | sí en una terminal; en un chat, sin verificar | sí en una terminal; en un chat, sin verificar |
| En un canal, una imagen que adjuntas llega a cada miembro que despierta como imagen donde su chat la acepta, y como su ruta en los demás casos | sí en el chat; en una terminal, su ruta | enviada como imagen en el chat; en una terminal, su ruta | enviada como imagen en el chat; en una terminal, su ruta | enviada como imagen en el chat; en una terminal, su ruta | enviada como imagen en el chat; en una terminal, su ruta | enviada como imagen en el chat; en una terminal, su ruta | sin verificar en el chat; en una terminal, su ruta | enviada como imagen en el chat; en una terminal, su ruta |
| En un canal, un miembro cuya conversación allí llega a 120 mil tokens de contexto empieza su siguiente respuesta en una nueva, con sus notas y los últimos 20 mensajes | sí | sí | no, solo tras 30 minutos sin actividad | no, solo tras 30 minutos sin actividad | no, solo tras 30 minutos sin actividad | no, solo tras 30 minutos sin actividad | no, solo tras 30 minutos sin actividad | sí |
| En un canal, un modelo pequeño elige a qué miembros despierta tu mensaje, además del que nombras | sí | no, responden todos | no, responden todos | no, responden todos | no, responden todos | no, responden todos | no, responden todos | no, responden todos |
| Una tarea espera a los comandos y subagentes que el agente dejó corriendo en segundo plano, en lugar de volver con una respuesta a medias | en el chat; en una terminal desde la próxima versión de lich-plugin | no | no | no | en una terminal | no | comandos en segundo plano, en el chat | no |
| Se repinta con el aspecto nuevo al cambiar lich entre un tema claro y uno oscuro | sí | no | no | sí | sí | no | sí | no |
| Campana cuando el agente está bloqueado esperándote | sí | sí | sí | sí | no | desde Crush 0.99.0 | no | no |
| Ctrl+Shift+I salta a la siguiente sesión que te espera | sí | sí | sí | sí | no | desde Crush 0.99.0 | no | no |
| Un programa en la terminal del agente puede fijar la tarjeta (OSC 7501) mientras el agente corre | no | no | no | no | no | antes de Crush 0.99.0 | no | no |
| De vuelta en un shell sin marcas de prompt tras salir del agente, un programa puede volver a fijar la tarjeta | sí | no | no | no | no | sí | sí | no |
| La bandeja lista las sesiones que te esperan y las que trabajan, y su icono lleva un punto | sí | sí | sí | sí | solo las que trabajan | desde Crush 0.99.0 | solo las que trabajan | solo las que trabajan |
| La tarjeta avisa cuando la conversación se está compactando | en el chat | en el chat | en el chat: solo un /compact que escribes | en el chat: solo un /compact o /summarize que escribes | en el chat: solo un /compact que escribes | en el chat | sin verificar | en el chat |
| En un chat, una llamada a una herramienta de lich dice lo que hizo con su propio icono, y la sesión a la que llegó queda a un clic | sí | sí | no | no | no | no | no | no |
| Filtro de la barra lateral por estado: En espera, En ejecución, Sin leer | sí | sí | sí | sí | no En espera | desde Crush 0.99.0; en versiones anteriores, siempre Inactiva | no En espera | no En espera |
| Si tu agente lo ejecuta dentro de otra sesión (`claude -p`, `cursor-agent -p`), no aparece en la tarjeta de esa sesión | sí | sí | sí | sí | sí | sí | sí | no |
| Además de las herramientas para llegar a tus otras sesiones, al agente se le indica cuándo usarlas (pasar trabajo a una sesión en su propio worktree) | sí | sí, salvo que tu `config.toml` defina `developer_instructions` | sí | sí | sí | sí | no medido | sí |
| La máquina no entra en reposo mientras corre un turno | sí | sí | sí | sí | sí | desde Crush 0.99.0 | sí | sí |
| Las sesiones que se pasan mensajes sin trabajar entre ellos, dos o en un ciclo de varias, se detienen | sí | sí | sí | sí | sí | desde Crush 0.99.0 | sí | sí |
| **Último turno** en Cambios, con el resumen del agente | sí | sí | sí | sí | sí | no | sí | sí |
| La campana y el tooltip de la barra lateral muestran el comienzo del último mensaje del agente cuando termina un turno | sí | sí | sí | sí | sí | en un chat; en una terminal, desde Crush 0.99.0 mientras su proceso sigue en marcha | solo en un chat | sí |
| Buscar en la conversación desde la paleta | sí | sí | sí | sí | sí | sí | no | sí |
| Reanudar una conversación iniciada fuera de lich, desde la pestaña Historial de la paleta | sí | sí | sí | sí | sí | Linux; macOS y Windows sin probar | sí | sí; no una iniciada en el motor V3 de Kiro |
| Un pegado largo puede llegar como texto editable en vez de un marcador plegado (Ajustes › Proveedores, desactivado por defecto) | sí | no | no | sí | no medido | no, se convierte en un adjunto `paste_N.txt` | no | sí |
| Bifurcar una conversación en un nuevo worktree, o en su propio checkout | sí | sí | sí | sí | no | no | no | no |
| Un agente bifurca su propia conversación (`lich open --fork`); en un worktree nuevo empieza en el último commit, sin los cambios sin commitear | sí | sí | sí | sí | no | no | no | no |
| Una bifurcación cuelga de su sesión de origen en el árbol de la barra lateral | sí | sí | sí | sí | no | no | no | no |
| Aviso cuando retomas, desde la propia app del agente, una conversación que otra tarjeta tiene abierta | sí | en tu próximo prompt | en tu próximo prompt, sin probar | no | sí | en tu próximo prompt desde Crush 0.99.0; en versiones anteriores, en su próxima llamada a una herramienta | no | sí |
| Avisado cuando edita un archivo que otra sesión editó minutos antes, y qué sesión fue | sí | sí | sí | sí | sí | desde Crush 0.99 | sí | con tu siguiente mensaje |
| Avisado, en su siguiente edición o comando, cuando un pull request fusionado desde el checkout de otra sesión entra en conflicto con su trabajo | sí | sí | sí | sí | sí | desde Crush 0.99 | en una terminal | con tu siguiente mensaje |
| Abrir una sesión con un esfuerzo de razonamiento elegido | sí | sí | sí | no | sí | no | en el nombre del modelo | sí |
| Abrir una sesión con ultracode activado | sí | no | no | no | no | no | no | no |
| Varias cuentas lado a lado como perfiles, cada una con su propio inicio de sesión completo, y una sesión movida a otra cuenta que sigue en la misma tarjeta (Ajustes › Proveedores) | sí, con sus propios plugins, modelo y esfuerzo por defecto en cada perfil y el resto de los ajustes de Personal compartidos por todos | sí, con sus propios plugins, modelo y esfuerzo por defecto en cada perfil y el resto de los ajustes de Personal compartidos por todos | sí, con sesión iniciada desde una tarjeta de terminal, con plugins, hooks, skills y servidores MCP en `~/.gemini/config` compartidos por todos los perfiles | sí, con sesión iniciada desde una tarjeta de terminal; una sesión no puede pasar a otro perfil, porque sus conversaciones están en la base de datos que guarda el inicio de sesión; el último modelo elegido es el predeterminado de todos los perfiles | sí, con sesión iniciada desde una tarjeta de terminal, con sus propios modelos por defecto en cada perfil y el resto de sus ajustes compartidos por todos los perfiles | no medido | Linux y Windows (en macOS su inicio de sesión está en el Llavero), con sesión iniciada desde una tarjeta de terminal, con `mcp.json`, hooks y skills compartidos por todos los perfiles | solo Linux (macOS guarda su inicio de sesión en el Llavero y en Windows nada lo mueve), con sesión iniciada desde una tarjeta de terminal, con sus conversaciones y su modelo por defecto compartidos por todos los perfiles |
| Una carpeta en la que confiaste en tu cuenta principal se abre sin la pregunta "trust this folder?" en todos los demás perfiles | sí | sí | sí | no pregunta nada | no pregunta nada | no medido | sí | no pregunta nada |
| Una sesión en sandbox se abre sin la pregunta "trust this folder?" | sí | sí | sí | no pregunta nada | no pregunta nada | sí, y ya no pregunta si inicializar el proyecto | sí | no pregunta nada |
| Un worktree de una carpeta en la que confiaste se abre sin la pregunta "trust this folder?" | sí | sí | sí | no pregunta nada | no pregunta nada | sí, y ya no pregunta si inicializar el proyecto | sí | no pregunta nada |
| Dirigir una sesión mostrada como chat desde `lich control` o un agente: prompt, detener, modelo, esfuerzo, compactar, conversación nueva, slash command; una sesión en su terminal se rechaza | sí | sí; el modelo o el esfuerzo vale desde tu próximo mensaje | sí | sí | sí | sí, salvo compactar | sin verificar | sí, sin esfuerzo, y el modelo solo entre turnos |
| Un subagente que inicia el agente se ejecuta como una sesión de lich con su propia tarjeta, en el checkout de la sesión que lo pidió, entrega su informe completo y se cierra al terminar; sus propios subagentes también reciben tarjeta, un nivel más abajo | sí | sí | sí | sí | sí | sí | en una terminal; su chat no ejecuta hooks | sí |
| Una tarjeta de subagente arranca con lich y las instrucciones del proyecto, y solo con lo que elijas en Settings › Subagents | servidores MCP, plugins y memoria; tus hooks siempre vienen | no, la tarjeta lo trae todo | no, la tarjeta lo trae todo | servidores MCP y la configuración de Claude Code; los plugins siempre vienen | extensiones, skills y reglas; los servidores MCP siempre vienen | no, la tarjeta lo trae todo | no, la tarjeta lo trae todo | no, la tarjeta lo trae todo |
| Los asientos de canal y las sesiones de rutina de un bot arrancan con los servidores MCP de lich y del bot, sin tu configuración ni tu memoria | sí; tus hooks siempre vienen | servidores MCP y memorias; los plugins siempre vienen | no, lo traen todo | servidores MCP y la configuración de Claude Code; los plugins siempre vienen | extensiones, skills y reglas; los servidores MCP siempre vienen | no, lo traen todo | no, lo traen todo | no, lo traen todo |
| Contexto, costo y uso del plan tal como los midió el propio CLI | en un chat; en una terminal, solo la ventana de contexto, desde Claude Code 2.1.345 | contexto | contexto y costo; en una terminal, el porcentaje que muestra el propio Antigravity y el límite en que compacta, desde 1.5.30 | no | no | no | no | contexto |
| Delegar en privado desde un subagente o un paso de workflow | sí | sí | sí | sí | sí | sí | sí | sí |
| Una sesión reanudada conserva el modelo y el esfuerzo que tenía | solo el modelo | sí | no | modelo | sí | en un chat | modelo | modelo; esfuerzo sin probar |
| Un resultado te sigue esperando después de interrumpir la espera | sí | sí | sí | sí | no | sí | sí | sí |
| Una tarea que entregas a otra sesión informa "sin respuesta" en cuanto ese agente termina su turno sin responder | sí | sí | sí | sí | sí | no, espera al plazo | sí | sí |
| Las tareas en cola en una sesión ocupada vuelven cada una con su propia respuesta | sí; en su terminal, dos leídas en un mismo turno pueden volver como "sin respuesta" hasta que responde cada una | sí en un chat; su terminal sin verificar | sí en un chat; su terminal sin verificar | sí en un chat; su terminal sin verificar | sí en un chat; su terminal sin verificar | sí en un chat; su terminal sin verificar | sí en un chat; en su terminal, una en cola detrás de otro mensaje puede volver como "sin respuesta" antes de tiempo | sí en un chat; su terminal sin verificar |
| Los mensajes propios de lich al agente (tareas entregadas, resultados listos, avisos) en el idioma de prompt que elijas | sí | sí | sí | sí | sí | sí | sí | sí |
| Se le indica al iniciarse, en el idioma de prompt, que reparta el trabajo como sesiones de lich en vez de subagentes ocultos | sí | no | no | no | sí | no | no | no |
| La tarjeta de la sesión abre un navegador que el agente conduce, junto al terminal de la sesión | sí | sí | sí | sí | sí | sí | sí | sí |
| Una página que el agente hace para mostrarte (un informe, un diagrama, un mockup) se abre en ese navegador desde una carpeta propia de la sesión, fuera del checkout, que dura lo que dure la sesión | sí, aunque Claude Code puede seguir publicándola en claude.ai con su propia herramienta Artifact | sí | sí | sí | sí | sí | sí | sí |
| Una skill para escribir una extensión de lich, que solo corre cuando la llamas (`/lich:extension`) | sí | sí, como `$lich:extension` | sí, pero el agente la ve en cada turno: Antigravity no puede reservar una skill para uso manual | sí, como `/lich-extension` (opencode 1) o desde `/skills` (opencode 2) | sí, como `/skill:lich-extension` | sí, desde la paleta de comandos | sí, pero el agente la ve en cada turno: Cursor le muestra al agente toda skill de un plugin | no: Kiro no puede sacar una skill del contexto del agente |
| La sesión puede mostrarse como chat en lugar de su terminal, alternando entre ambos en la misma conversación | sí | sí | sí | sí | sí | desde Crush 1.2.0 | sin verificar | sí |
| Una sesión nueva se abre como chat, o en su terminal cuando Ajustes › Proveedores lo indica | sí | sí | sí | sí | sí | desde Crush 1.2.0; antes, siempre en su terminal | sin verificar | sí |
| Un proyecto sin sesiones muestra la caja de mensaje, y enviar el primero abre la sesión | sí | sí | sí | sí | sí | desde Crush 1.2.0; antes, un botón Nueva sesión | sin verificar | sí |
| Una sesión mostrada como chat recibe las tareas y los avisos que le envían otras sesiones | sí | sí; responder con las herramientas de lich desde el chat sin verificar | sí; responder con las herramientas de lich desde el chat sin verificar | sí; responder con las herramientas de lich desde el chat sin verificar | sí; responder con las herramientas de lich desde el chat sin verificar | sí | sin verificar | sí; responder con las herramientas de lich desde el chat sin verificar |
| Un chat cuyo turno espera las respuestas de otras sesiones muestra cuáles, con Detener | sí | sin verificar | sin verificar | sin verificar | sin verificar | sin verificar | sin verificar | sin verificar |
| En el chat, elegir el modelo, el esfuerzo y el modo que ofrece el agente | sí, incluido un modo que ejecuta todas las herramientas sin preguntar | sí, incluido un modo que ejecuta todas las herramientas sin preguntar; el cambio vale desde tu próximo mensaje | sí | sí | sí | sí | sin verificar | modelo y modo, sin esfuerzo |
| Settings › Providers fija el modelo y el esfuerzo con que empieza un chat nuevo, para cada perfil y cada proyecto, entre lo que ofreció el último chat del agente; una terminal mantiene la configuración del propio agente | sí | sí | sí | sí | sí | sí | sin verificar | solo el modelo |
| En un chat, un turno que el agente rechaza por no haber iniciado sesión ofrece Log in sobre el campo de mensaje, para el perfil de la sesión en su máquina | sí | sí | sin verificar | sin verificar | sin verificar | no | sin verificar | sin verificar |
| En un chat que se vuelve a abrir tras reiniciar lich, cada uno de tus mensajes muestra la hora a la que lo enviaste | sí | sí: la hora en que empezó su turno | no: aparece con la hora del reinicio | no: aparece con la hora del reinicio | no: aparece con la hora del reinicio | no: aparece con la hora del reinicio | no: aparece con la hora del reinicio | no: aparece con la hora del reinicio |
| En el chat, un permiso que el agente marca para que ninguna tecla suelta lo apruebe sugiere Denegar y no acepta teclas numéricas | sí | no: nunca lo marca | no: nunca lo marca | no: nunca lo marca | no: nunca lo marca | no: nunca lo marca | no: nunca lo marca | no: nunca lo marca |
| En el chat, las preguntas del agente llegan en una tarjeta que respondes con un clic o una tecla | sí | sin verificar | sí | sí en opencode 1; opencode 2 sin verificar | sí | sí | sin verificar | no: Kiro pregunta en texto |
| En el chat, un plan que el agente pide empezar llega en una tarjeta con el plan, para empezar aceptando todas las ediciones o aprobando cada una, o seguir planificando diciendo qué cambiar | sí; las opciones de su terminal de limpiar el contexto, omitir permisos, modo auto y Ultraplan no aparecen | no: el chat no tiene modo plan | sin verificar | sin verificar; opencode pregunta con su propia pregunta, que llega como tarjeta de pregunta | sin verificar | no | sin verificar | sin verificar |
| En el chat, escribir / al inicio de una línea lista los comandos y las skills del agente para completarlos | sí, con las skills marcadas | solo skills, escritas como `$nombre` | sí | sí | sí | sí | sin verificar | sí |
| En el chat, escribir @ al inicio de una palabra lista los archivos y carpetas del proyecto, para poner una ruta en el mensaje | sí; Claude Code lee el archivo por su cuenta | sí; la ruta va como texto y el agente la abre con sus propias herramientas | sí; la ruta va como texto, lo que el agente hace con ella sin verificar | sí; la ruta va como texto, lo que el agente hace con ella sin verificar | sí; la ruta va como texto, lo que el agente hace con ella sin verificar | sí; la ruta va como texto, lo que el agente hace con ella sin verificar | sin verificar | sí; la ruta va como texto, lo que el agente hace con ella sin verificar |
| En el chat, una línea que empieza con ! corre como comando de shell en el proyecto, sin el agente y sin pedir permiso | sí; el agente recibe la salida y responde, como con el ! del propio Claude Code | sí; el agente lo ve con tu siguiente mensaje, y el chat no lo muestra tras reiniciarse | no: la línea va al agente tal cual | sí en opencode 1, y el agente lo ve; opencode 2 envía la línea tal cual | no: la línea va al agente tal cual | no: la línea va al agente tal cual | no: la línea va al agente tal cual | no: la línea va al agente tal cual |
| En el chat, una compactación se ve mientras corre y deja una línea con los tokens de antes y de después | sí | sí | solo un /compact que escribes | solo un /compact o /summarize que escribes | solo un /compact que escribes | las que hace por su cuenta, no un /compact que escribes | sin verificar | sí, sin el recuento de tokens |
| En el chat, Shift+Tab pasa al siguiente modo que ofrece el agente, nunca a uno que ejecuta todas las herramientas sin preguntar | sí, en el orden del propio Claude Code | sí | sí | sí | sí | sí | sin verificar | sí |
| En el chat, /mcp lista los servidores MCP del agente con sus herramientas, para apagar o encender uno, reconectarlo o iniciar sesión, y /skills lista sus skills para apagarlas o encenderlas | sí; una skill que apagas se guarda en `.claude/settings.local.json` del checkout | sí; en un perfil que no es el de tu cuenta principal, el cambio se deshace la próxima vez que una sesión arranca en él | no | no | no | no | no | no |
| En el chat, /plugin lista los plugins del agente para instalar, actualizar, desactivar o desinstalar, y sus marketplaces para añadir, actualizar o quitar | sí; una actualización se aplica cuando el chat se reinicia | sí; instala solo para ti, desde los marketplaces de tu máquina, y no actualiza plugins | no | no | no | no | no | no |
| El plugin de lich funciona en cada sesión que abre lich, aunque se haya desactivado o quitado en la configuración del propio agente | sí | se vuelve a activar al abrir cada sesión; una sesión ya abierta lo recibe en su siguiente conversación | se vuelve a activar al abrir cada sesión | sí | sí | no se puede desactivar; si se quitan sus líneas del crushrc, lich las vuelve a escribir | sí | no se puede desactivar; si se borra el agente de lich, lich lo vuelve a escribir |
| Skills y servidores MCP de la biblioteca de lich (Ajustes › Skills, Servidores MCP), activados o desactivados por proveedor y por perfil | sí, por sesión | skills escritas en su carpeta de skills, un interruptor para todos los perfiles; servidores MCP por sesión | skills escritas en su carpeta de skills; servidores MCP todavía no | sí, por sesión | skills por sesión; servidores MCP escritos en su mcp.json, un interruptor para todos los perfiles | skills por sesión, salvo en Windows; servidores MCP todavía no | skills por sesión; servidores MCP escritos en ~/.cursor/mcp.json, un interruptor para todos los perfiles | skills escritas en su carpeta de skills, un interruptor para todos los perfiles; servidores MCP todavía no |
| Una skill o un servidor MCP instalado en el proveedor aparece en Ajustes para moverlo a la biblioteca de lich, desactivado donde estaba, nunca borrado | sí; los servidores MCP mediante su propia CLI, salvo uno que envía cabeceras propias | sí; los servidores MCP mediante su propia CLI, salvo uno que envía cabeceras propias | sí | sí | sí | sí | sí | sí |
| Los servidores MCP propios de un proyecto aparecen en Ajustes › Servidores MCP de ese proyecto, nunca se mueven | sí, .mcp.json y su ámbito local | sí, .codex/config.toml | no | sí, opencode.json | no, aún no se leen | sí, crush.json | sí, .cursor/mcp.json | sí, .kiro/settings/mcp.json |
| Ajustes › Plugins lista los plugins que carga el proveedor y activa o desactiva cada uno | sí, por perfil; en un proyecto, escrito en .claude/settings.local.json | sí, por perfil | sí | listados, sin interruptor: opencode solo desactiva uno quitándolo | sí, un interruptor para todos los perfiles | no: no admite plugins | carga los de Claude Code, que aparecen allí | no: no admite plugins |
| En el chat, /permissions lista las reglas de permitir, preguntar y denegar del agente y las carpetas donde puede trabajar, para añadir una regla a un archivo de configuración o quitarla | sí; las carpetas se listan, pero no se añaden ni se quitan | lista los modos para elegir uno, porque Codex no tiene reglas | no | no | no | no | no | no |
| En el chat, /hooks lista los hooks del agente por evento | sí; solo para leer, como en su propio /hooks | sí; para confiar en un hook, o apagarlo y encenderlo | no | no | no | no | no | no |
| En el chat, /memory lista los archivos de instrucciones que carga el agente y las memorias que guardó, para abrirlos y editarlos, y activa o desactiva la memoria automática; /agents lista sus subagentes, para abrir el archivo de uno o añadir otro | sí | sí; /memory lista los AGENTS.md que cargó la conversación y /agents los roles que declara tu `config.toml`, sin los integrados y sin forma de añadir uno | no | no | no | no | no | no |
| En el chat, una llamada a una herramienta aparece en cuanto empieza, con su tiempo corriendo, y guarda cuánto duró | sí | sí; una conversación releída no muestra tiempos | sin verificar | sin verificar | sin verificar | sí | sin verificar | sin verificar |
| En el chat, un mensaje escrito mientras el agente trabaja espera en una cola que entra en el turno cuando el agente empieza su siguiente herramienta, o al terminar el turno, o se fuerza dentro del turno en curso | sí | sí | en cola; forzarlo detiene el turno y lo envía después | en cola; forzarlo detiene el turno y lo envía después | en cola; forzarlo detiene el turno y lo envía después | en cola; forzarlo detiene el turno y lo envía después | sin verificar | en cola; forzarlo detiene el turno y lo envía después |
| En el chat, la lista de tareas del agente queda sobre la caja de mensaje mientras le quedan tareas | sí; un `CLAUDE_CODE_ENABLE_TODO_TOOLS` que exportes tú se respeta, y en 0 oculta la lista en los modelos Claude 5 | sí; una conversación retomada la muestra cuando el agente la actualiza | sin verificar | sin verificar | sí | sin verificar | sin verificar | sin verificar |
| En el chat, cada comando que el agente dejó corriendo en segundo plano tiene una línea sobre la caja de mensaje; ábrala para leer su salida y detener uno | sí; se detienen con el proceso del chat, al pasar a TUI, con /new o al pasar al modo YOLO | no | no | no | no | no | no | no |
| En el chat, Ctrl+B pasa a segundo plano un comando que el agente está esperando, que sigue ejecutándose mientras el agente continúa | sí; la línea que muestra al agente trabajando avisa cuándo se puede | no | no | no | no | no | no | no |
| En el chat, un workflow que el agente dejó en marcha aparece sobre el cuadro de mensaje, con cuántos de sus agentes terminaron y cuáles siguen, y se abre para mostrar cada agente | sí; solo para seguirlo, y termina con el proceso del chat | no | no | no | no | no | no | no |
| En el chat, una imagen que adjuntas llega al agente como imagen, y cualquier otro archivo como su ruta en tu mensaje | sí | enviada como imagen; sin verificar que el agente la vea | enviada como imagen; sin verificar que el agente la vea | enviada como imagen; sin verificar que el agente la vea | enviada como imagen; sin verificar que el agente la vea | sí, con un modelo que acepte imágenes; una enviada sin texto va como su ruta | sin verificar | enviada como imagen; sin verificar que el agente la vea |
| En el chat, cuando termina un turno que empezaste, la caja de mensaje vacía sugiere lo que escribirías a continuación, y Tab la pone en la caja | sí | sí; lich se lo pide al mismo modelo con esfuerzo bajo, lo que gasta un poco de tu plan | no | no | no | no | no | no |
| En el chat, cuando se responde tu primer mensaje, la sesión toma nombre de él, con una llamada al mismo agente con esfuerzo bajo, lo que gasta un poco de tu plan | sí | sí; sin verificar en una cuenta real | no: dejaría una conversación en su historial | sí; solo opencode 1, y su sesión desechable se borra | sí; sin verificar en una cuenta real | no: Crush le pone el nombre | no: dejaría un chat en su historial y cambiaría tu modelo por defecto | no: dejaría una conversación en su historial |
| En el chat, una línea sobre el cuadro de mensaje cuenta los subagentes que el agente ejecuta dentro de sí mismo y los lista | sí | no | no | sí | sí | sí | sí | sí |
| En el chat, el menú de modos dice qué hace cada modo en ese agente | sí | sí | el modo por defecto; los demás solo si el agente los describe | Plan; los demás con las palabras del agente, si las hay | el modo por defecto; los demás con las palabras del agente, si las hay | solo si el agente los describe | solo si el agente los describe | solo si el agente los describe |
| Un mensaje que detienes antes de que el agente lo responda vuelve a la caja de mensaje y sale del chat | sí | sí | hasta que el chat se abre de nuevo | hasta que el chat se abre de nuevo | hasta que el chat se abre de nuevo | hasta que el chat se abre de nuevo | no verificado | hasta que el chat se abre de nuevo |

</details>

Ninguna de estas diferencias es un descuido, y [`docs/ceilings.md`](docs/ceilings.md)
cuenta qué se midió detrás de cada una.

## Configuración

- **Proveedores.** En Ajustes › Proveedores defines la ruta del binario de cada
  agente y el predeterminado para todos los proyectos; un proyecto puede
  cambiarlo. Si no defines ninguna ruta, lich ejecuta el primer binario que
  encuentre en el `PATH` de tu login shell, y `lich doctor` avisa cuando hay más
  de una versión.
- **Chat.** En Ajustes › Chat defines hasta qué ancho crece un chat y las
  palabras que muestra mientras el agente trabaja.
- **Editor.** Un archivo cuyo servidor de lenguaje está en tu `PATH` lo usa, sin
  nada que configurar. En Ajustes › Editor activas el modo Vim (Neovim 0.10 o
  posterior) y los números de línea relativos.
- **Pie de ventana.** En Ajustes › Apariencia, arrastra sus elementos para elegir
  qué muestra. El costo arranca oculto, porque esa cifra solo tiene sentido si
  pagas por token.
- **Worktrees.** Con un archivo `.worktreeinclude` en el proyecto eliges qué
  archivos ignorados por git se copian a cada worktree nuevo.
- **Hooks de sesión.** Instala el
  [plugin de lich](https://github.com/lichdotdev/lich-plugin) desde Ajustes y
  cada sesión le pone título a su tarjeta y refresca el estado de git en
  cuanto escribe un archivo.
- **Scripts.** En [docs/stability.md](docs/stability.md) está escrito en qué
  partes de lich puedes apoyarte desde un script.

## Privacidad y actualizaciones

Todo corre en tu máquina: sin cuenta, sin login, sin telemetría. lich solo se
conecta a la red para esto:

- **Actualizaciones**: consulta la última versión en GitHub Releases al arrancar
  y cada hora, y la lista de versiones del plugin de lich al arrancar.
- **Uso del plan**: el endpoint de uso de cada proveedor (Anthropic, OpenAI,
  Cursor, OpenCode Go), con el mismo login que ya usa el agente, como mucho cada
  cinco minutos. El plan de Antigravity se lee de `agy`.
- **Precios**: la tabla pública de precios de LiteLLM en GitHub, una sola vez por
  cada modelo que no esté en la tabla que trae lich.

El instalador de Windows se actualiza en el lugar; Homebrew, Scoop, AUR y los
paquetes de Linux se actualizan con su gestor de paquetes, y lich te da el
comando. ¿Algo no funciona? `lich doctor` revisa tu instalación y `lich rage`
junta un reporte de bug en un solo archivo sin subir nada. Antes de que adjuntes
el archivo de log, Ajustes › Ayuda te dice qué contiene (rutas, nombres de
proyectos y de ramas, tu login de gh, nunca un token de sesión). Los bugs y los
pedidos de funciones van a [Issues](https://github.com/lichdotdev/lich/issues);
lo que cambió en cada versión está en [CHANGELOG.md](CHANGELOG.md).

## Compilar desde el código fuente

lich son dos binarios: `lich`, un backend estático en Go puro, y `lich-native`,
la ventana, compilada con cgo desde `native/`. Necesitas **Go 1.27.0+** y
**[Task](https://taskfile.dev)**; la ventana suma un toolchain de C, los
paquetes de sistema de Gio, la `libturbojpeg` de libjpeg-turbo en Linux y una
`libghostty-vt` compilada desde el commit en
`native/GHOSTTY_COMMIT`. [`native/slice.sh`](native/slice.sh) explica cómo, y
[`docs/native-window.md`](docs/native-window.md) describe la ventana.

```bash
task build          # binario del backend -> bin/lich
task build:native   # ventana -> bin/lich-native
task run            # compila + ejecuta
task test           # suites de Go
task package        # .deb + .rpm + Arch .pkg.tar.zst en bin/ (requiere nfpm)
```

Sumar otro agente toca una docena de archivos repartidos en dos repositorios:
[`docs/adding-a-provider.md`](docs/adding-a-provider.md) es el mapa.

## Patrocinadores

lich lo escribe y lo mantiene una sola persona. El patrocinio paga el tiempo
que se le dedica y mantiene el proyecto independiente: la app no tiene una
versión de pago y no la va a tener.

[**Hazte patrocinador**](https://github.com/sponsors/omartelo)

<!-- sponsor-names: monthly sponsors go here -->

### Apoyos puntuales

<!-- backers: one-time supporters go here -->

Todavía nadie.

## Licencia

[AGPL-3.0-only](LICENSE) © 2026 omartelo

lich es software libre: puedes usarlo, estudiarlo, modificarlo y redistribuirlo
bajo los términos de la GNU Affero General Public License v3. Cualquier obra
derivada que se distribuya o se ofrezca a través de la red debe publicarse bajo
la misma licencia. Las versiones hasta la v0.9.0, inclusive, siguen bajo
licencia MIT.
