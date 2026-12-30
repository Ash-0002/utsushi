package service

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/background"
	"github.com/Ash-0002/utsushi/backend/internal/notify"
)

type slowSender struct{ sent bool }

func (s *slowSender) Enabled() bool { return true }
func (s *slowSender) Send(context.Context, notify.Message) error {
	time.Sleep(50 * time.Millisecond)
	s.sent = true
	return nil
}

// Lambda freezes the process once it has replied, so its entry point waits
// here first. If the alert were an ordinary goroutine this would not see it.
func TestBackgroundWaitCoversTheOwnerAlert(t *testing.T) {
	s := &slowSender{}
	sendOwnerAlert(context.Background(), s, slog.Default(), notify.Message{}, "UTS-1")
	background.Wait()
	if !s.sent {
		t.Error("the reply would have been sent before the alert email")
	}
}
