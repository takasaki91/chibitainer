package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

type Container struct {
	RootFS   string
	Hostname string
	PidsMax  string
}

func main() {

	c := &Container{
		RootFS:   "rootfs",
		Hostname: "chibitainer",
		PidsMax:  "10",
	}

	if err := runMain(c); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runMain(c *Container) error {
	if len(os.Args) < 2 {
		return fmt.Errorf("Usage: ./chibitainer run <command>\n")
	}

	switch os.Args[1] {
	case "run":
		return c.Parent()
	case "child":
		return c.Child()
	default:
		return fmt.Errorf("Unknown command: %s", os.Args[1])
	}
}

func (c *Container) Parent() error {
	fmt.Printf("[Parent] PID: %d, spawning child...\n", os.Getpid())

	cmd := exec.Command("/proc/self/exe", append([]string{"child"}, os.Args[2:]...)...)

	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUTS | // new hostname namespace
			syscall.CLONE_NEWPID | // New process PID namespace
			syscall.CLONE_NEWNS, // New mount (filesystem) namespace
	}

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()

}

func (c *Container) Child() error {
	fmt.Printf("[child] PID: %d, entering isolation...\n", os.Getpid())

	if err := c.limitResources(); err != nil {
		return err
	}
	if err := syscall.Sethostname([]byte(c.Hostname)); err != nil {
		return fmt.Errorf("Failed to set hostname: %w", err)
	}
	if err := c.setupFilesystem(); err != nil {
		return err
	}

	cmd := exec.Command(os.Args[2], os.Args[3:]...)

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	defer syscall.Unmount("proc", 0)

	return cmd.Run()

}

func (c *Container) limitResources() error {
	cgPath := "/sys/fs/cgroup/chibitainer"
	os.MkdirAll(cgPath, 0755)

	if err := os.WriteFile(cgPath+"/cgroup.procs", []byte(fmt.Sprintf("%d", os.Getpid())), 0644); err != nil {
		return fmt.Errorf("cgourp: Failed to add process: %w", err)
	}

	if err := os.WriteFile(cgPath+"/pids.max", []byte(c.PidsMax), 0644); err != nil {
		return fmt.Errorf("cgroup: Failed to set pids.max: %w", err)
	}
	return nil
}

func (c *Container) setupFilesystem() error {
	if err := syscall.Chroot(c.RootFS); err != nil {
		return fmt.Errorf("Failed to chroot: %w\n", err)
	}

	if err := os.Chdir("/"); err != nil {
		return fmt.Errorf("Failed to chdir to /: %w\n", err)
	}

	if err := syscall.Mount("proc", "proc", "proc", 0, ""); err != nil {
		return fmt.Errorf("Failed to mount proc: %w", err)
	}
	return nil
}

func run() error {
	fmt.Printf("[Parent] PID: %d, spawning child...\n", os.Getpid())

	cmd := exec.Command("/proc/self/exe", append([]string{"child"}, os.Args[2:]...)...)

	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUTS | // new hostname namespace
			syscall.CLONE_NEWPID | // New process PID namespace
			syscall.CLONE_NEWNS, // New mount (filesystem) namespace
	}

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}

func child() error {
	fmt.Printf("[child] PID: %d, entering isolation...\n", os.Getpid())

	cgPath := "/sys/fs/cgroup/chibitainer"

	if err := os.MkdirAll(cgPath, 0755); err != nil && !os.IsExist(err) {
		return fmt.Errorf("Failed to create cgroup dir: %w", err)
	}

	if err := os.WriteFile(cgPath+"/cgroup.procs", []byte(fmt.Sprintf("%d", os.Getpid())), 0644); err != nil {
		return fmt.Errorf("Failed to add process to cgroup: %w", err)
	}

	if err := os.WriteFile(cgPath+"/pids.max", []byte("10"), 0644); err != nil {
		return fmt.Errorf("Failed to set pids.max: %w", err)
	}

	defer os.Remove(cgPath)

	if err := syscall.Sethostname([]byte("chibitainer")); err != nil {
		return fmt.Errorf("Failed to set hostname: %w", err)
	}

	if err := syscall.Chroot("rootfs"); err != nil {
		return fmt.Errorf("Failed to chroot: %w\n", err)
	}

	if err := os.Chdir("/"); err != nil {
		return fmt.Errorf("Failed to chdir to /: %w\n", err)
	}

	if err := syscall.Mount("proc", "proc", "proc", 0, ""); err != nil {
		return fmt.Errorf("Failed to mount proc: %w", err)
	}

	cmd := exec.Command(os.Args[2], os.Args[3:]...)

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	defer syscall.Unmount("proc", 0)

	return cmd.Run()
}
