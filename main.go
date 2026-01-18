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

	pipeR, pipeW, err := os.Pipe()

	if err != nil {
		return fmt.Errorf("Pipe failed, %w", err)
	}

	defer pipeW.Close()

	cmd := exec.Command("/proc/self/exe", append([]string{"child"}, os.Args[2:]...)...)

	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUTS | // new hostname namespace
			syscall.CLONE_NEWPID | // New process PID namespace
			syscall.CLONE_NEWNS | // New mount (filesystem) namespace
			syscall.CLONE_NEWNET,
	}

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	cmd.ExtraFiles = []*os.File{pipeR}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("Start failed %w", err)
	}

	if err := setupNetwork(cmd.Process.Pid); err != nil {
		cmd.Process.Kill()
		return fmt.Errorf("Network setup failed %w", err)
	}

	pipeW.Close()

	return cmd.Wait()
}

func (c *Container) Child() error {
	fmt.Printf("[child] PID: %d, entering isolation...\n", os.Getpid())

	pipe := os.NewFile(3, "pipe")

	b := make([]byte, 1)
	pipe.Read(b)
	pipe.Close()

	fmt.Println("[child] Network ready! Configure IP...")

	if err := exec.Command("ip", "link", "set", "lo", "up").Run(); err != nil {
		return fmt.Errorf("Failed to set lo up.: %w", err)
	}

	if err := exec.Command("ip", "addr", "add", "10.0.0.2/24", "dev", "veth-guest").Run(); err != nil {
		return fmt.Errorf("Failed to add ip: %w", err)
	}

	if err := exec.Command("ip", "link", "set", "veth-guest", "up").Run(); err != nil {
		return fmt.Errorf("Failed to set veth-guest up: %w", err)
	}

	if err := exec.Command("ip", "route", "add", "default", "via", "10.0.0.1").Run(); err != nil {
		return fmt.Errorf("Failed to add default gateway: %w", err)
	}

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
	opts := "lowerdir=rootfs,upperdir=upper,workdir=work"

	if err := syscall.Mount("overlay", "merged", "overlay", 0, opts); err != nil {
		return fmt.Errorf("Failed to mount overlay: %w\n", err)
	}

	if err := syscall.Chroot("merged"); err != nil {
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

func setupNetwork(pid int) error {
	if err := exec.Command("ip", "link", "add", "veth-host", "type", "veth", "peer", "name", "veth-guest").Run(); err != nil {
		return fmt.Errorf("Failed to create veth peer %w", err)
	}

	if err := exec.Command("ip", "link", "set", "veth-guest", "netns", fmt.Sprintf("%d", pid)).Run(); err != nil {
		return fmt.Errorf("Failed to move veth to ns: %w", err)
	}

	if err := exec.Command("ip", "addr", "add", "10.0.0.1/24", "dev", "veth-host").Run(); err != nil {
		return fmt.Errorf("Failed to add ip to veth-host: %w", err)
	}

	if err := exec.Command("ip", "link", "set", "veth-host", "up").Run(); err != nil {
		return fmt.Errorf("Failed to set veth-host up: %w", err)
	}

	return nil
}
