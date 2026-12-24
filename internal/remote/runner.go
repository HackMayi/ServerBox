package remote

import (
	"bytes"
	"context"
	"errors"
	"golang.org/x/crypto/ssh"
	"io"
	"sync"
	"time"
)

var ErrOverflow = errors.New("remote output limit exceeded")
var ErrOpen = errors.New("remote channel unavailable")

// BoundedBuffer rejects the entire overflowing write and cancels its command.
// Bytes and String return snapshots, including while a cancelled worker is finishing.
type BoundedBuffer struct {
	mu       sync.Mutex
	data     bytes.Buffer
	Limit    int
	Cancel   context.CancelCauseFunc
	Overflow error
}

func (b *BoundedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(p) > b.Limit-b.data.Len() {
		err := b.Overflow
		if err == nil {
			err = ErrOverflow
		}
		if b.Cancel != nil {
			b.Cancel(err)
		}
		return 0, err
	}
	return b.data.Write(p)
}
func (b *BoundedBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return bytes.Clone(b.data.Bytes())
}
func (b *BoundedBuffer) String() string { return string(b.Bytes()) }
func (b *BoundedBuffer) Len() int       { b.mu.Lock(); defer b.mu.Unlock(); return b.data.Len() }

type Options struct {
	StdoutLimit, StderrLimit int
	Overflow                 error
	Output                   io.Writer
	// Slots are retained until the worker returns, even after caller cancellation.
	Slots    chan struct{}
	Busy     error
	Finished func()
}

type Result struct {
	Stdout, Stderr []byte
	Err, Cause     error
}

// Run owns command cancellation, bounded capture, and worker lifetime.
func Run(parent context.Context, options Options, work func(context.Context, io.Writer, io.Writer) error) Result {
	if options.Slots != nil {
		select {
		case options.Slots <- struct{}{}:
		default:
			return Result{Err: options.Busy}
		}
	}
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	out := &BoundedBuffer{Limit: options.StdoutLimit, Cancel: cancel, Overflow: options.Overflow}
	stderr := &BoundedBuffer{Limit: options.StderrLimit, Cancel: cancel, Overflow: options.Overflow}
	var output io.Writer = out
	if options.Output != nil {
		output = options.Output
	}
	done := make(chan error, 1)
	go func() {
		defer func() {
			if options.Slots != nil {
				<-options.Slots
			}
		}()
		err := work(ctx, output, stderr)
		// Publish after Finished so a completed collection immediately releases its identity slot.
		if options.Finished != nil {
			options.Finished()
			options.Finished = nil
		}
		done <- err
	}()
	select {
	case err := <-done:
		return Result{Stdout: out.Bytes(), Stderr: stderr.Bytes(), Err: err, Cause: context.Cause(ctx)}
	case <-ctx.Done():
		return Result{Cause: context.Cause(ctx)}
	}
}

// Execute closes only the command channel; cancellation never closes the shared transport.
// OpenTimeout covers channel creation and Start, then stops before Wait for streaming commands.
func Execute(ctx context.Context, client *ssh.Client, command string, stdout, stderr io.Writer, valid func() bool, openTimeout time.Duration, openError error) error {
	return execute(ctx, client, command, stdout, stderr, valid, openTimeout, openError, nil)
}

func ExecuteStarted(ctx context.Context, client *ssh.Client, command string, stdout, stderr io.Writer, valid func() bool, started func()) error {
	return execute(ctx, client, command, stdout, stderr, valid, 0, nil, started)
}

func execute(ctx context.Context, client *ssh.Client, command string, stdout, stderr io.Writer, valid func() bool, openTimeout time.Duration, openError error, started func()) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var timer *time.Timer
	if openTimeout > 0 {
		timer = time.AfterFunc(openTimeout, func() { cancel(openError) })
		defer timer.Stop()
	}
	done := make(chan error, 1)
	go func() {
		ch, err := client.NewSession()
		if err != nil {
			done <- errors.Join(ErrOpen, err)
			return
		}
		defer ch.Close()
		if ctx.Err() != nil {
			done <- context.Cause(ctx)
			return
		}
		if valid != nil && !valid() {
			done <- errors.New("remote session replaced")
			return
		}
		stop := context.AfterFunc(ctx, func() { _ = ch.Close() })
		defer stop()
		ch.Stdout, ch.Stderr = stdout, stderr
		if err := ch.Start(command); err != nil {
			done <- err
			return
		}
		if timer != nil {
			timer.Stop()
		}
		if started != nil {
			started()
		}
		done <- ch.Wait()
	}()
	// Keep this worker alive until NewSession returns so outer Run retains its quota.
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		<-done
		return context.Cause(ctx)
	}
}
