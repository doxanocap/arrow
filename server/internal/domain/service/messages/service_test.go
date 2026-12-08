package messages_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/doxanocap/arrow/server/internal/domain/entity"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/errs"
	"github.com/doxanocap/arrow/server/internal/domain/service/messages"
	"github.com/doxanocap/arrow/server/internal/domain/service/messages/contracts"
	"github.com/doxanocap/arrow/server/internal/domain/service/resolver"
	"github.com/doxanocap/arrow/server/internal/pkg/config"
	"github.com/doxanocap/arrow/server/internal/pkg/templates"
)

type takeRepo struct {
	contracts.Repo
	receivedAt *time.Time
}

func (*takeRepo) Tx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *takeRepo) UpdateInbox(_ context.Context, _ dto.InboxFilter, update dto.InboxUpdate) (int64, error) {
	r.receivedAt = update.ReceivedAt
	return 1, nil
}

type inboxLookup struct {
	resolver.Repo
	inbox entity.Inbox
	err   error
}

func (r *inboxLookup) GetMessage(context.Context, dto.GetMessageFilter) (dto.MessageView, error) {
	return dto.MessageView{State: r.inbox}, r.err
}

type tenv struct {
	ctx     context.Context
	service *messages.Service
	repo    *takeRepo
	lookup  *inboxLookup
	caller  entity.Agent
	id      uuid.UUID
}

func newTenv(t *testing.T, receivedAt *time.Time) *tenv {
	t.Helper()

	caller, err := entity.ScanAgent(1, "reviewer", "review", "", types.HarnessCodex, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	inbox, err := entity.ScanInbox(id, caller.ID(), "queued", receivedAt, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	repo := &takeRepo{}
	lookup := &inboxLookup{inbox: inbox}
	delivery := resolver.NewService(lookup, nil, nil, config.Telegram{}, templates.Template{}, nil)
	return &tenv{
		ctx:     t.Context(),
		service: messages.NewService(repo, delivery),
		repo:    repo,
		lookup:  lookup,
		caller:  caller,
		id:      id,
	}
}

func TestTake(t *testing.T) {
	for _, tc := range []struct {
		name       string
		receivedAt *time.Time
		lookupErr  error
		wantStatus int
		wantUpdate bool
	}{
		{
			name:       "записывает первое принятие",
			wantUpdate: true,
		},
		{
			name:       "сохраняет время повторного принятия",
			receivedAt: new(time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)),
		},
		{
			name:       "возвращает 404 для отсутствующего сообщения",
			lookupErr:  errs.ErrEntityNotFound,
			wantStatus: http.StatusNotFound,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTenv(t, tc.receivedAt)
			env.lookup.err = tc.lookupErr

			err := env.service.Take(env.ctx, env.caller, env.id)

			if tc.wantStatus == 0 {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				var httpErr *errs.HTTPError
				if !errors.As(err, &httpErr) || httpErr.StatusCode != tc.wantStatus {
					t.Fatalf("expected HTTP status %d, got %v", tc.wantStatus, err)
				}
			}
			if (env.repo.receivedAt != nil) != tc.wantUpdate {
				t.Fatalf("received_at update = %v, want update %t", env.repo.receivedAt, tc.wantUpdate)
			}
		})
	}
}
