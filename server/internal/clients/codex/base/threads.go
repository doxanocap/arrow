package base

import (
	"context"

	"braces.dev/errtrace"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
)

type listThreadsParams struct {
	CWD            string   `json:"cwd"`
	Limit          int      `json:"limit"`
	SortKey        string   `json:"sortKey"`
	SortDirection  string   `json:"sortDirection"`
	Archived       bool     `json:"archived"`
	ModelProviders []string `json:"modelProviders"`
	Cursor         string   `json:"cursor,omitempty"`
}

type listThreadsResult struct {
	Data       []threadResult `json:"data"`
	NextCursor *string        `json:"nextCursor"`
}

type threadResult struct {
	ID        string  `json:"id"`
	Name      *string `json:"name"`
	UpdatedAt *int64  `json:"updatedAt"`
}

type resumeThreadParams struct {
	ThreadID              string `json:"threadId"`
	CWD                   string `json:"cwd"`
	DeveloperInstructions string `json:"developerInstructions"`
	ExcludeTurns          bool   `json:"excludeTurns"`
}

type sessionResult struct {
	Thread sessionThread `json:"thread"`
}

type sessionThread struct {
	ID string `json:"id"`
}

func (c *Client) Resume(ctx context.Context, sessionID, cwd, instructions string) (string, error) {
	rpc, err := c.openRPC(ctx)
	if err != nil {
		return "", errtrace.Wrap(err)
	}
	defer rpc.close()

	return rpc.thread("thread/resume", resumeThreadParams{
		ThreadID:              sessionID,
		CWD:                   cwd,
		DeveloperInstructions: instructions,
		ExcludeTurns:          true,
	})
}

func (c *rpcConn) thread(method string, params any) (string, error) {
	var result sessionResult
	if err := c.call(method, params, &result); err != nil {
		return "", errtrace.Wrap(err)
	}
	if result.Thread.ID == "" {
		return "", errtrace.New("Codex session ID is missing")
	}
	return result.Thread.ID, nil
}

func (c *Client) ListThreads(ctx context.Context, cwd, cursor string) (dto.ThreadPage, error) {
	rpc, err := c.openRPC(ctx)
	if err != nil {
		return dto.ThreadPage{}, errtrace.Wrap(err)
	}
	defer rpc.close()

	params := listThreadsParams{
		CWD:            cwd,
		Limit:          25,
		SortKey:        "updated_at",
		SortDirection:  "desc",
		ModelProviders: []string{},
		Cursor:         cursor,
	}
	var result listThreadsResult
	if err := rpc.call("thread/list", params, &result); err != nil {
		return dto.ThreadPage{}, errtrace.Wrap(err)
	}
	if result.Data == nil {
		return dto.ThreadPage{}, errtrace.New("invalid Codex thread list")
	}

	page := dto.ThreadPage{
		Threads:    make([]dto.Thread, 0, len(result.Data)),
		NextCursor: result.NextCursor,
	}
	for _, thread := range result.Data {
		if thread.ID == "" || thread.UpdatedAt == nil {
			return dto.ThreadPage{}, errtrace.New("invalid Codex thread metadata")
		}
		page.Threads = append(page.Threads, dto.Thread{
			ID:        thread.ID,
			Name:      thread.Name,
			UpdatedAt: *thread.UpdatedAt,
		})
	}
	return page, nil
}
