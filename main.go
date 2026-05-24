package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

const cgroupPath = "/sys/fs/cgroup/tinydocker"

func main() {
	if len(os.Args) < 3 {
		fmt.Println("usage: tinydocker run <command> [args...]")
		os.Exit(1)
	}

	switch os.Args[1] {
	case "run":
		run()
	case "child":
		child()
	default:
		fmt.Printf("unknown subcommand: %s\n", os.Args[1])
		os.Exit(1)
	}
}

func run() {
	fmt.Printf("[parent] running %v as PID %d\n", os.Args[2:], os.Getpid())

	cmd := exec.Command("/proc/self/exe", append([]string{"child"}, os.Args[2:]...)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUTS | syscall.CLONE_NEWPID | syscall.CLONE_NEWNS,
	}

	runErr := cmd.Run()

	cleanupCgroup()

	if runErr != nil {
		if exitErr, ok := runErr.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		fmt.Printf("[parent] error: %v\n", runErr)
		os.Exit(1)
	}

}

func child() {
	fmt.Printf("[child] running %v as PID %d\n", os.Args[2:], os.Getpid())

	// Set the container hostname
	if err := syscall.Sethostname([]byte("container")); err != nil {
		fmt.Printf("[child] sethostname error: %v\n", err)
		os.Exit(1)
	}

	setupCgroup()

	if err := syscall.Chroot("./rootfs"); err != nil {
		fmt.Printf("[child] chroot error: %v\n", err)
		os.Exit(1)
	}

	if err := syscall.Chdir("/"); err != nil {
		fmt.Printf("[child] chdir error: %v\n", err)
		os.Exit(1)
	}

	if err := syscall.Mount("proc", "/proc", "proc", 0, ""); err != nil {
		fmt.Printf("[child] mount /proc error: %v\n", err)
		os.Exit(1)
	}

	cmd := exec.Command(os.Args[2], os.Args[3:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	cmd.Env = []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"TERM=xterm",
		"HOME=/root",
		"PS1=container:\\w# ",
	}

	if err := cmd.Run(); err != nil {
		_ = syscall.Unmount("/proc", 0)
		if exitErr, ok := err.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		fmt.Printf("[child] error: %v\n", err)
		os.Exit(1)
	}

	if err := syscall.Unmount("/proc", 0); err != nil {
		fmt.Printf("[child] unmount /proc error: %v\n", err)
	}
}

func setupCgroup() {
	if err := os.MkdirAll(cgroupPath, 0755); err != nil {
		fmt.Printf("[child] mkdir cgroup error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("[child] cgroup created at %s\n", cgroupPath)

	write := func(file, value string) {
		if err := os.WriteFile(cgroupPath+"/"+file, []byte(value), 0644); err != nil {
			fmt.Printf("[child] write %s error: %v\n", file, err)
		}
	}

	write("pids.max", "20")
	write("memory.max", "104857600")
	write("cpu.max", "50000 100000")

	write("cgroup.procs", fmt.Sprintf("%d", os.Getpid()))

}

func cleanupCgroup() {
	if err := os.Remove(cgroupPath); err != nil {
		if !os.IsNotExist(err) {
			fmt.Printf("[parent] cleanup cgroup error: %v\n", err)
		}
	}
}

func cgroup() string {
	cgroupRoot := "/sys/fs/cgroup"
	containerCgroup := cgroupRoot + "/tinydocker"

	if err := os.MkdirAll(containerCgroup, 0755); err != nil {
		fmt.Printf("[child] mkdir cgroup error: %v\n", err)
		os.Exit(1)
	}

	write := func(file, value string) {
		if err := os.WriteFile(containerCgroup+"/"+file, []byte(value), 0644); err != nil {
			fmt.Printf("[child] write %s error: %v\n", file, err)
		}
	}

	write("pids.max", "20")
	write("memory.max", "104857600")
	write("cpu.max", "50000 100000")

	pid := fmt.Sprintf("%d", os.Getpid())
	write("cgroup.procs", pid)

	return containerCgroup
}
