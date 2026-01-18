package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

type Container struct {
	RootFS   string
	Hostname string
	PidsMax  int
	IP       string
	Commands []string
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s run <command>\n", os.Args[0])
		os.Exit(1)
	}

	switch os.Args[1] {
	case "run":
		runParent()
	case "child":
		runChild()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s", os.Args[1])
		os.Exit(1)
	}
}

func parseArgs(args []string) (*Container, error) {
	fs := flag.NewFlagSet("chibitainer", flag.ExitOnError)

	rootfs := fs.String("rootfs", "rootfs", "Path to rootfs")
	hostname := fs.String("hostname", "chibitainer", "Container hostname")
	pids := fs.Int("pids", 20, "Max pids")
	ip := fs.String("ip", "10.0.0.2", "Container IP address")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	if fs.NArg() < 1 {
		return nil, fmt.Errorf("command is required")
	}

	return &Container{
		RootFS:   *rootfs,
		Hostname: *hostname,
		PidsMax:  *pids,
		IP:       *ip,
		Commands: fs.Args(),
	}, nil
}

func runParent() {
	c, err := parseArgs(os.Args[2:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing args: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("[Parent] PID: %d, Config: %+v\n", os.Getpid(), c)

	pipeR, pipeW, err := os.Pipe()
	if err != nil {
		panic(err)
	}

	defer pipeW.Close()

	args := []string{"child"}
	args = append(args, "--rootfs", c.RootFS)
	args = append(args, "--hostname", c.Hostname)
	args = append(args, "--pids", fmt.Sprintf("%d", c.PidsMax))
	args = append(args, "--ip", c.IP)
	args = append(args, c.Commands...)

	cmd := exec.Command("/proc/self/exe", args...)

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
		fmt.Fprintf(os.Stderr, "Start failed: %v\n", err)
		os.Exit(1)
	}

	if err := setupNetwork(cmd.Process.Pid); err != nil {
		cmd.Process.Kill()
		fmt.Fprintf(os.Stderr, "Network setup failed %v\n", err)
		os.Exit(1)
	}

	pipeW.Close()
	cmd.Wait()
}

func runChild() {
	c, err := parseArgs(os.Args[2:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing args: %v\n", err)
		os.Exit(1)
	}

	pipe := os.NewFile(3, "pipe")

	b := make([]byte, 1)
	pipe.Read(b)
	pipe.Close()

	fmt.Printf("[child] Starting... IP=%s, PidsMax=%d\n", c.IP, c.PidsMax)

	mustRun("ip", "link", "set", "lo", "up")
	mustRun("ip", "addr", "add", c.IP+"/24", "dev", "veth-guest")
	mustRun("ip", "link", "set", "veth-guest", "up")
	mustRun("ip", "route", "add", "default", "via", "10.0.0.1")

	if err := limitResources(c); err != nil {
		fmt.Fprintf(os.Stderr, "Limit failed: %v\n", err)
		os.Exit(1)
	}

	if err := syscall.Sethostname([]byte(c.Hostname)); err != nil {
		panic(err)
	}
	if err := setupFilesystem(c); err != nil {
		panic(err)
	}

	cmd := exec.Command(c.Commands[0], c.Commands[1:]...)

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	defer syscall.Unmount("proc", 0)

	if err := cmd.Run(); err != nil {
		os.Exit(1)
	}
}

func mustRun(name string, args ...string) {
	if err := exec.Command(name, args...).Run(); err != nil {
		panic(fmt.Errorf("Command %s failed: %w", name, err))
	}
}

func setupNetwork(pid int) error {
	if err := exec.Command("ip", "link", "add", "veth-host", "type", "veth", "peer", "name", "veth-guest").Run(); err != nil {
		return err
	}

	if err := exec.Command("ip", "link", "set", "veth-guest", "netns", fmt.Sprintf("%d", pid)).Run(); err != nil {
		return err
	}

	if err := exec.Command("ip", "addr", "add", "10.0.0.1/24", "dev", "veth-host").Run(); err != nil {
		return err
	}

	if err := exec.Command("ip", "link", "set", "veth-host", "up").Run(); err != nil {
		return err
	}

	return nil
}

func limitResources(c *Container) error {
	cgPath := "/sys/fs/cgroup/chibitainer"
	os.MkdirAll(cgPath, 0755)

	os.WriteFile(cgPath+"/cgroup.procs", []byte(fmt.Sprintf("%d", os.Getpid())), 0644)
	return os.WriteFile(cgPath+"/pids.max", []byte(fmt.Sprintf("%d", c.PidsMax)), 0644)
}

func setupFilesystem(c *Container) error {
	opts := fmt.Sprintf("lowerdir=%s,upperdir=upper,workdir=work", c.RootFS)

	if err := syscall.Mount("overlay", "merged", "overlay", 0, opts); err != nil {
		return err
	}

	if err := syscall.Chroot("merged"); err != nil {
		return err
	}

	if err := os.Chdir("/"); err != nil {
		return err
	}

	if err := syscall.Mount("proc", "proc", "proc", 0, ""); err != nil {
		return err
	}
	return nil
}
