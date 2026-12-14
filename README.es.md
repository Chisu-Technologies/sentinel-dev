<!-- translated-from: README.md @ adeef98 on 2026-11-11 -->
[English](README.md) · Español

> Traducción de [README.md](README.md) hecha a partir del commit `adeef98`. Si difieren,
> prevalece el inglés. El resto de la documentación está en inglés.

[![ci](https://github.com/Chisu-Technologies/sentinel-dev/actions/workflows/ci.yml/badge.svg)](https://github.com/Chisu-Technologies/sentinel-dev/actions/workflows/ci.yml)
[![policy](https://github.com/Chisu-Technologies/sentinel-dev/actions/workflows/policy.yml/badge.svg)](https://github.com/Chisu-Technologies/sentinel-dev/actions/workflows/policy.yml)

# Sentinel

**Tu agente de programación escribe el cambio. Sentinel lo ejecuta en un sandbox, hace
que lo pruebe un QA que no lo escribió y abre un pull request al que tú haces merge.**

> **Deja que tu agente lo instale.** Dile a Claude Code, Codex, la app de Claude o de
> ChatGPT o Cursor: *«Instala Sentinel en este ordenador desde
> https://github.com/Chisu-Technologies/sentinel-dev, siguiendo su INSTALL.md.»*
> [INSTALL.md](INSTALL.md) tiene los pasos que sigue.

Sentinel corre en tu ordenador, en Docker. Le das una tarea, o un cambio que hizo tu
agente. Trabaja en un sandbox que nunca tiene tus llaves, un QA que no escribió el
cambio lo prueba y un QA adversarial intenta romperlo. El resultado es un pull request
para que lo revises; el agente no puede hacer merge.

Una revisión de código lee tu cambio. Sentinel lo ejecuta: tus tests corren contra tu
rama y contra su base, el QA escribe el test que faltaba y el pull request lleva la
evidencia. Su veredicto es el estado de commit `sentinel/verification`, que una regla
de rama puede exigir.

> **Pre-alfa.** Lo que describe esta página corre en un ordenador. El comando se prueba
> en Linux, macOS y Windows; Sentinel entero solo se ha instalado desde cero en Windows.
> Correrlo en un servidor por ssh, y lo que lista el [roadmap](docs/roadmap.md), no
> está terminado.

## Cómo funciona

```console
$ sentinel up --email tu@ejemplo.com       # arranca Sentinel en este ordenador
$ claude plugin install sentinel@chisu-sentinel
> Manda este cambio a Sentinel             # pídeselo a Claude Code, en tu repositorio
```

- **El comando `sentinel`** arranca Sentinel en Docker y le conecta tus agentes de
  programación. Funciona en Linux, macOS y Windows.
- **Sentinel** corre en Docker en el mismo ordenador: un panel en http://localhost:8080
  y un sandbox para cada tarea. Trabaja en tus repositorios con la sesión de la CLI de
  GitHub.
- **Tu agente de programación** le manda el trabajo. Con Claude Code y el plugin, el
  plan que ya pagas contesta a los agentes de cada tarea, el QA incluido. Una llave de
  modelo, tu plan de ChatGPT o un modelo en este ordenador pueden hacerlo en su lugar.
- **GitHub** recibe un pull request, que solo se abre después de que el QA aprobó.

Lee [cómo funciona](docs/how-it-works.md) y los [comandos](docs/commands.md).

## En qué se apoya

- **Un pull request que se comprobó.** Un agente de QA distinto del que escribió el
  cambio corre los tests y lo comprueba contra la tarea, y otro intenta romperlo,
  antes de que se abra el pull request.
- **Corridas que no se pierden.** Cada paso de una corrida se guarda al terminar. Una
  corrida que se para, en su límite o porque nadie contestó una sesión, sigue desde
  el trabajo que guardó: `sentinel resume`, o tu agente.
- **Reglas activas sin configurar nada.** Un límite de gasto por corrida, un sandbox
  endurecido y la prohibición de hacer merge. Una corrida que llega a su límite se
  pausa, y la reanudas con un límite mayor u otro modelo.

## Empieza

Necesitas Docker en marcha y la [CLI de GitHub](https://cli.github.com) con sesión
(`gh auth login`). [INSTALL.md](INSTALL.md) tiene todos los pasos; en resumen:

En Linux y macOS:

```bash
curl -fsSL https://raw.githubusercontent.com/Chisu-Technologies/sentinel-dev/main/scripts/install.sh | sh
```

En Windows, en PowerShell:

```powershell
irm https://raw.githubusercontent.com/Chisu-Technologies/sentinel-dev/main/scripts/install.ps1 | iex
```

```bash
sentinel up --email tu@ejemplo.com
```

```bash
sentinel login
```

Añade en el panel el repositorio en el que quieres que trabaje Sentinel, en
Settings › Repositories. Después, en Claude Code:

```bash
claude plugin marketplace add Chisu-Technologies/sentinel-dev
```

```bash
claude plugin install sentinel@chisu-sentinel
```

Abre Claude Code en ese repositorio y pídele que mande un cambio a Sentinel.
`sentinel doctor` revisa esta máquina, `sentinel runs` lista las corridas y
`sentinel uninstall --yes` vuelve a quitar Sentinel.

Qué hace el instalador, y cómo comprobar una descarga, está en
[instalar el comando](docs/install.md). Con Go 1.26 o posterior también puedes
compilarlo: `go install github.com/Chisu-Technologies/sentinel-dev/cmd/sentinel@latest`.

## Ediciones

| Edición | Para quién | Se paga con |
| --- | --- | --- |
| Abierta | Una persona o un equipo pequeño, en su propio servidor y con sus propias llaves de modelo | Nada |
| Alojada | Quien no quiere operar un servidor | Una suscripción |
| Teams | Varios servidores, inicio de sesión único, auditoría, una bóveda central de llaves y límites por equipo | Una licencia anual |
| Enterprise | En tus instalaciones o en nube privada, también sin acceso a internet | Un contrato |

El QA, las corridas duraderas y la prohibición de hacer merge forman parte de la
edición abierta. Las ediciones de pago están previstas y no están en este repositorio.

En la edición abierta, el comando `sentinel` y el plugin de Claude Code, que son este
repositorio, son Apache-2.0. El motor que arrancan, con su panel, su API, su worker y
su sandbox, funciona sin coste desde imágenes públicas. Su código no está publicado;
si lo estará, no está decidido todavía.

## Qué sale de tu máquina

En la edición abierta, tu código y tus prompts van a tres sitios: tu servidor, GitHub
y el proveedor de modelos que elijas. El servicio de Sentinel recibirá un inicio de
sesión con GitHub y conteos de uso, como cuántas corridas hubo, cuánto duraron, qué
modelo usaron y cómo terminaron. No recibirá prompts, código ni diffs. La lista exacta
no es definitiva; estará en la [página de privacidad](docs/privacy.md) antes de la
primera versión, y lo que no esté en ella no se enviará.

Hoy `sentinel cancel`, `sentinel pull`, `sentinel resume`, `sentinel run`,
`sentinel stop`, `sentinel verify`, `sentinel runs` y `sentinel watch` son los
comandos que contactan con un servidor de Sentinel, el de `SENTINEL_URL`. Envían tu
llave de API, y el nombre del repositorio y el número del pull request (`verify`), el
id de un run (`cancel`, `pull`, `resume`, `watch`), nada más (`stop`), o la tarea, el
nombre del repositorio, el commit que GitHub ya tiene y un parche de tu árbol de
trabajo (`run`); leen el estado de tus runs, y `watch` también sus últimas líneas de
log. Solo `sentinel run` lee tu árbol de trabajo y lo envía, como el parche que lista
`sentinel run --dry-run`. `sentinel update` contacta solo con GitHub, para la última
versión del comando; donde Claude Code tiene el plugin de Sentinel, hace que Claude
Code lo actualice desde este repositorio.

## Requisitos

- Docker: Docker Desktop en Windows y macOS, Docker Engine en Linux.
- git, y la CLI de GitHub (`gh`) con sesión en la cuenta de cuyos repositorios se
  ocupa Sentinel.
- Algo que conteste a los agentes de una tarea: Claude Code con el plugin, con tu plan;
  una llave de modelo; tu plan de ChatGPT; o un modelo servido en este ordenador.
- Memoria: medido en Windows con una tarea en marcha, los contenedores de Sentinel
  usaron unos 2 GB, el sandbox de la tarea incluido.

Para correrlo en un servidor por ssh (`sentinel setup`): Ubuntu 22.04, Ubuntu 24.04 o
Debian 12, en x86_64 o arm64, con root o sudo sin contraseña. Todavía no se ha medido
en un servidor limpio.

## Licencia y contribuciones

Este repositorio es Apache-2.0; mira [LICENSE](LICENSE), [NOTICE](NOTICE) y
[THIRD_PARTY-NOTICES.md](THIRD_PARTY-NOTICES.md). Las imágenes del motor se usan sin
coste, y su código no está en este repositorio. Las vulnerabilidades se reportan en
privado como explica [SECURITY.md](SECURITY.md). Las contribuciones necesitan la firma
DCO; mira [CONTRIBUTING.md](CONTRIBUTING.md) y el
[código de conducta](CODE_OF_CONDUCT.md).

---

Sentinel no tiene relación con Microsoft Sentinel.
