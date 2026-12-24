package application

import (
	"context"
	"errors"
	"io"
	"serverbox/internal/remote"
	"time"
)

func (a *Application) healthCheck(id, command string) ([]byte, error) {
	value, ok := a.sessions.Load(id)
	s, valid := value.(*session)
	if !ok || !valid || s.client == nil || s.ended.Load() {
		return nil, errors.New("SSH 会话未连接")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	result := remote.Run(ctx, remote.Options{StdoutLimit: 32 << 10, StderrLimit: 4096}, func(ctx context.Context, out, stderr io.Writer) error {
		return remote.Execute(ctx, s.client, command, out, stderr, nil, 0, nil)
	})
	if result.Cause != nil {
		return nil, result.Cause
	}
	return result.Stdout, result.Err
}
