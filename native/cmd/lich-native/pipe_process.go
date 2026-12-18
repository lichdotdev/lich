package main

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"time"
)

// pipeWaitDelay bounds cmd.Wait when cmd.Stderr is an io.Writer and a
// grandchild inherited the pipe and outlives the server.
const pipeWaitDelay = time.Second

// pipeProcess runs cmd over OS pipes so waiting on exit never races stdout reads.
type pipeProcess struct {
	stdin  *os.File
	stdout *os.File
	cmd    *exec.Cmd
	exited chan struct{}

	closeOnce sync.Once
	closeErr  error
}

func startPipeProcess(cmd *exec.Cmd) (*pipeProcess, error) {
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		_ = inR.Close()
		_ = inW.Close()
		return nil, err
	}
	cmd.Stdin, cmd.Stdout = inR, outW
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = pipeWaitDelay
	}
	if err := cmd.Start(); err != nil {
		for _, f := range []*os.File{inR, inW, outR, outW} {
			_ = f.Close()
		}
		return nil, err
	}
	_ = inR.Close()
	_ = outW.Close()
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	return &pipeProcess{stdin: inW, stdout: outR, cmd: cmd, exited: exited}, nil
}

// close closes stdout only after exit so readers see EOF before the handle closes.
func (p *pipeProcess) close(grace time.Duration) error {
	p.closeOnce.Do(func() {
		err := p.stdin.Close()
		p.waitExit(grace)
		p.closeErr = errors.Join(err, p.stdout.Close())
	})
	return p.closeErr
}

func (p *pipeProcess) waitExit(grace time.Duration) {
	t := time.AfterFunc(grace, func() { _ = p.cmd.Process.Kill() })
	<-p.exited
	t.Stop()
}
