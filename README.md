# tinydocker

A tiny container runtime written from scratch in Go to understand how Docker actually works under the hood.

```
$ sudo ./tinydocker run /bin/sh
[parent] running [/bin/sh] as PID 9425
[child]  running [/bin/sh] as PID 1
container:/# cat /etc/os-release
NAME="Alpine Linux"
PRETTY_NAME="Alpine Linux v3.20"
container:/# hostname
container
container:/# ps
PID   USER     TIME  COMMAND
    1 root      0:00 /proc/self/exe child /bin/sh
    7 root      0:00 /bin/sh
   11 root      0:00 ps
container:/# exit
$ hostname
jason-omarchy
```

The host is Arch Linux. The container thinks it's on Alpine. Same kernel.

## Why I built this

I had Docker on my CV but realised I couldn't actually explain what a container _is_ at the kernel level. So I built one, on purpose, with no libraries doing the work for me. Just Go calling Linux syscalls directly.

Turns out a "container" isn't one thing — it's a combination of three Linux kernel features wrapped around a process:

- **Namespaces** — isolate what the process can see (other processes, hostname, mounts)
- **chroot** — change what the process thinks the filesystem root is
- **Cgroups** — limit how much of the system the process can use (CPU, memory, etc.)

Docker is a polished orchestrator on top of these primitives. The primitives themselves are just syscalls and a virtual filesystem.

## What tinydocker does

- Spawns a process inside new **UTS**, **PID**, and **Mount** namespaces (`syscall.CLONE_NEW*`)
- **`chroot`**s the process into a downloaded Alpine Linux rootfs
- Mounts a fresh `/proc` inside the container so `ps` shows only the container's processes
- Sets up a **cgroups v2** group at `/sys/fs/cgroup/tinydocker/` and enforces:
  - 100 MB memory limit
  - Max 20 processes (fork-bomb protection)
  - 50% of one CPU core
- Forwards exit codes properly, like Docker does
- Cleans up the cgroup folder after the container exits

All in ~120 lines of Go.

## Architecture

```
You type:  sudo ./tinydocker run /bin/sh
                       │
                       ▼
              ┌────────────────────┐
              │   tinydocker       │   parent process
              │   (parent)         │
              └─────────┬──────────┘
                        │  re-execs itself with CLONE_NEW{UTS,PID,NS}
                        ▼
              ┌────────────────────┐
              │   tinydocker       │   child process,
              │   (child)          │   inside new namespaces
              └─────────┬──────────┘
                        │  1. sethostname("container")
                        │  2. setup cgroup at /sys/fs/cgroup/tinydocker/
                        │  3. chroot to ./rootfs (Alpine)
                        │  4. chdir("/")
                        │  5. mount /proc
                        │  6. exec /bin/sh
                        ▼
                  /bin/sh in container
                  (sees Alpine, PID 1, limited RAM)
```

The re-exec via `/proc/self/exe` is the same trick that runc (the runtime inside Docker) uses. You can't set up a new PID namespace and then "step into it" — namespaces are applied at process creation. So the parent spawns a child with the right namespace flags, and the child does the rest of the setup before exec'ing the user's command.

## Requirements

- Linux with cgroups v2 enabled (Arch, recent Debian/Ubuntu, Fedora 31+, etc.)
- Go 1.21+
- `sudo` access (namespaces and cgroup writes require root)

To check if you're on cgroups v2:

```bash
stat -fc %T /sys/fs/cgroup    # should print "cgroup2fs"
```

## Quick start

```bash
git clone https://github.com/jasbuildaweb/tinydocker.git
cd tinydocker
./setup.sh                    # downloads the Alpine rootfs
go build -o tinydocker
sudo ./tinydocker run /bin/sh
```

Inside the container, try these to feel the isolation:

```bash
hostname                       # → "container"
cat /etc/os-release            # → Alpine Linux
ps                             # → only the container's processes
ls /                           # → Alpine's filesystem, not yours
echo $$                        # → small PID, not your host PID
exit
```

Then on the host:

```bash
hostname                       # → your real hostname, untouched
```

## Seeing the cgroup in action

While a container is running, open a second terminal on the host:

```bash
cat /sys/fs/cgroup/tinydocker/memory.max    # → 104857600 (100 MB)
cat /sys/fs/cgroup/tinydocker/pids.max      # → 20
cat /sys/fs/cgroup/tinydocker/cpu.max       # → 50000 100000
cat /sys/fs/cgroup/tinydocker/cgroup.procs  # → the container's PIDs
```

When the container exits, the parent cleans up the cgroup folder. You can watch it appear and disappear with:

```bash
watch -n 0.5 'ls /sys/fs/cgroup/ | grep tinydocker'
```

## What I learned building this

- **A "container" is not a thing the kernel knows about.** The kernel knows about namespaces, cgroups, and chroot. "Container" is just the word we use when those three are combined around a process.
- **`/proc/self/exe` re-execution** is the standard trick for "do setup, then transform into the user's command." Real container runtimes (runc, gVisor) use the same pattern.
- **Cgroups v2 is a filesystem API.** Limiting memory is literally `echo 100M > memory.max`. The kernel watches the files.
- **`$PATH` is userspace.** The kernel does chroot, but the shell still uses its inherited `$PATH` until you reset the environment. (I learned this by chrooting into Alpine and having every command come back as "not found" because `$PATH` was pointing to Arch's binary paths.)
- **The boundary between "kernel handles this" and "userspace handles this"** matters more than I realised before this project.

## What it doesn't do (yet)

This is deliberately minimal. Things a real runtime would add:

- **Network namespace** + virtual ethernet pair so the container has its own network stack
- **User namespace** for rootless containers
- **`pivot_root`** instead of `chroot` (more secure — chroot is escapable with privileges)
- **OCI image format** support instead of raw rootfs tarballs
- **CLI flags** for resource limits (instead of hard-coded 100 MB)
- **Image layers** with overlayfs
- **Process replacement** via `syscall.Exec` so `/bin/sh` actually becomes PID 1 (right now PID 1 inside the namespace is tinydocker itself, with the shell as PID 7)

## References

The mental model that finally made this click for me:

- Liz Rice — _Containers From Scratch_ ([talk](https://www.youtube.com/watch?v=8fi7uSYlOdc))
- `man 7 namespaces` and `man 7 cgroups` on Linux
- The runc source code (intimidating but readable once you know the re-exec pattern)

---

Built in May 2026 while studying for an IT audit / DevOps career direction. Run it, break it, learn from it.