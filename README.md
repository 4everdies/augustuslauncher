<div align="center">

# AugustusLauncher

**loader for the Augustus client**

[![Stars](https://img.shields.io/github/stars/4everdies/augustuslauncher?style=for-the-badge&color=7891FF)](https://github.com/4everdies/augustuslauncher/stargazers)
[![Forks](https://img.shields.io/github/forks/4everdies/augustuslauncher?style=for-the-badge&color=7891FF)](https://github.com/4everdies/augustuslauncher/network/members)
[![Issues](https://img.shields.io/github/issues/4everdies/augustuslauncher?style=for-the-badge&color=7891FF)](https://github.com/4everdies/augustuslauncher/issues)

*make sure to drop a star ⭐️*
<img src="https://capsule-render.vercel.app/api?type=waving&height=120&section=header&fontSize=70&fontColor=FFFFFF&animation=fadeIn&theme=tokyonight" width="100%" />

</div>

## what is this

AugustusLauncher is a terminal installer for **OpenAugustus b4.23.3**. It provisions everything the client needs and starts it.

- JDK 8 (Liberica & Zulu)
- Visual C++ runtime (on Windows)
- Standalone client jar


## features
- **Platform aware** - Windows x64 and Linux x64
- **Integrity checks** - SHA-256 for the VC++ package, archive validation for the JDK, manifest validation for the jar
- **Beginner-friendly** - Designed to be simple and easy to use, even for beginners

## how to build

Requires **Go 1.22+**.

```bash
go mod tidy
go build -trimpath -ldflags "-s -w" -o AugustusLauncher.exe .
```

Linux:

```bash
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o augustus-launcher .
```

Or use the Makefile:

```bash
make windows
make linux
```

## how to run

```powershell
.\AugustusLauncher.exe
```

```bash
./augustus-launcher
```

Forward args to the client:

```powershell
.\AugustusLauncher.exe --username Steve
```

## where files go

| Platform | Directory |
|---|---|
| Windows | `%LOCALAPPDATA%\OpenAugustusLoader` |
| Linux | `${XDG_DATA_HOME:-$HOME/.local/share}/open-augustus-loader` |

Delete that folder to remove everything the launcher downloaded.

## legal stuff

According to the official [Minecraft guidelines](https://help.minecraft.net/hc/en-us/articles/4409139065613-Mods-for-Minecraft-Java-Edition), players are allowed to modify the game with mods.  
This project is not affiliated with Mojang, Microsoft, OpenAugustus or Skid-Technology.  
Use it at your own risk on public servers.

---

made by 4everdies
<img src="https://capsule-render.vercel.app/api?type=waving&height=100&section=footer&animation=fadeIn&theme=tokyonight" width="100%" />
