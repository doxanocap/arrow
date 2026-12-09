package claude

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"braces.dev/errtrace"
	"github.com/google/uuid"

	"github.com/doxanocap/arrow/server/internal/domain/entity/dto"
	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

const (
	transcriptCacheSize = 512
	threadNameLimit     = 80
	// folderNameLimit is where Claude Code starts shortening a project folder name.
	folderNameLimit = 200
)

var (
	markUser        = []byte(`"type":"user"`)
	markCustomTitle = []byte(`"type":"custom-title"`)
	markAgentName   = []byte(`"type":"agent-name"`)
)

// transcriptFile is a session file found in a project folder.
type transcriptFile struct {
	path    string
	id      uuid.UUID
	updated time.Time
	size    int64
}

// transcript is what the catalog needs from a session file. It stays valid
// while the file keeps its modification time and size.
type transcript struct {
	updated time.Time
	size    int64
	cwd     string
	name    *string
}

// transcriptLine holds the fields read from one JSONL line; the format is
// Claude Code's own, so everything else is ignored.
type transcriptLine struct {
	Type        string          `json:"type"`
	CWD         string          `json:"cwd"`
	IsSidechain bool            `json:"isSidechain"`
	CustomTitle string          `json:"customTitle"`
	AgentName   string          `json:"agentName"`
	Message     json.RawMessage `json:"message"`
}

// ListThreads returns one page of Claude Code sessions started in cwd, newest first.
// The folder is listed on every call, so new sessions appear at once; only the
// parsing of a session file is cached. Files without a prompt or with another
// cwd are skipped.
func (c *Client) ListThreads(ctx context.Context, cwd types.CWD, page dto.Page) (dto.ThreadPage, error) {
	files, err := c.listTranscripts(cwd)
	if err != nil {
		return dto.ThreadPage{}, errtrace.Wrap(err)
	}

	var (
		out  = dto.ThreadPage{Threads: make([]dto.Thread, 0, page.Limit)}
		last transcriptFile
	)
	for _, file := range files {
		if page.After != nil && !file.before(*page.After) {
			continue
		}

		meta, err := c.readTranscript(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return dto.ThreadPage{}, errtrace.Wrap(err)
		}
		if meta.cwd != cwd.String() {
			continue
		}

		if len(out.Threads) == page.Limit {
			next := last.cursor().Encode()
			out.NextCursor = &next

			break
		}

		last = file
		out.Threads = append(out.Threads, dto.Thread{
			ID:        file.id.String(),
			Name:      meta.name,
			UpdatedAt: file.updated.Unix(),
		})
	}

	return out, nil
}

// listTranscripts returns the session files of cwd, newest first. Claude Code
// names a project folder after its path with every non-alphanumeric character
// replaced by "-", so the folder only narrows the search: the real cwd is read
// from the file.
func (c *Client) listTranscripts(cwd types.CWD) ([]transcriptFile, error) {
	folders, err := os.ReadDir(c.projectsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errtrace.Wrap(err)
	}

	var (
		want  = projectFolder(cwd.String())
		files []transcriptFile
	)
	for _, folder := range folders {
		if !folder.IsDir() || !sameFolder(folder.Name(), want) {
			continue
		}

		dir := filepath.Join(c.projectsDir, folder.Name())
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, errtrace.Wrap(err)
		}

		for _, entry := range entries {
			id, err := uuid.Parse(strings.TrimSuffix(entry.Name(), ".jsonl"))
			if entry.IsDir() || err != nil {
				continue
			}

			info, err := entry.Info()
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, errtrace.Wrap(err)
			}

			files = append(files, transcriptFile{
				path: filepath.Join(dir, entry.Name()),
				id:   id,
				// A cursor keeps milliseconds, so ordering must not see more.
				updated: info.ModTime().UTC().Truncate(time.Millisecond),
				size:    info.Size(),
			})
		}
	}

	slices.SortFunc(files, func(a, b transcriptFile) int {
		return cmp.Or(
			b.updated.Compare(a.updated),
			bytes.Compare(b.id[:], a.id[:]),
		)
	})

	return files, nil
}

// readTranscript parses a session file unless the cache already holds its
// current version.
func (c *Client) readTranscript(file transcriptFile) (transcript, error) {
	cached, ok := c.transcripts.Get(file.path)
	if ok && cached.updated.Equal(file.updated) && cached.size == file.size {
		return cached, nil
	}

	meta, err := parseTranscript(file.path)
	if err != nil {
		return transcript{}, errtrace.Wrap(err)
	}

	meta.updated = file.updated
	meta.size = file.size
	c.transcripts.Add(file.path, meta)

	return meta, nil
}

// parseTranscript reads the working folder and the name of a session: the last
// custom title, else the agent name, else the first prompt. A transcript can be
// large, so only lines that may carry these fields are decoded.
func parseTranscript(path string) (transcript, error) {
	file, err := os.Open(path)
	if err != nil {
		return transcript{}, errtrace.Wrap(err)
	}
	defer file.Close()

	var (
		cwd    string
		custom string
		agent  string
		prompt string
	)
	reader := bufio.NewReader(file)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return transcript{}, errtrace.Wrap(err)
		}

		switch {
		case bytes.Contains(line, markCustomTitle):
			custom = cmp.Or(decodeLine(line).CustomTitle, custom)
		case bytes.Contains(line, markAgentName):
			agent = cmp.Or(decodeLine(line).AgentName, agent)
		case prompt == "" && bytes.Contains(line, markUser):
			decoded := decodeLine(line)
			if decoded.Type != "user" || decoded.IsSidechain {
				break
			}

			cwd = cmp.Or(cwd, decoded.CWD)
			prompt = promptText(decoded.Message)
		}

		if err != nil {
			break
		}
	}

	meta := transcript{cwd: filepath.Clean(cwd)}
	if name := shorten(cmp.Or(custom, agent, prompt)); name != "" {
		meta.name = &name
	}

	return meta, nil
}

// decodeLine returns the zero value for a line that is not valid JSON.
func decodeLine(line []byte) transcriptLine {
	var decoded transcriptLine
	if json.Unmarshal(line, &decoded) != nil {
		return transcriptLine{}
	}

	return decoded
}

// promptText returns the first text a person wrote in a user message. Tool
// results and command wrappers such as <command-name> are not a prompt.
func promptText(raw json.RawMessage) string {
	var message struct {
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(raw, &message) != nil {
		return ""
	}

	var text string
	if json.Unmarshal(message.Content, &text) == nil {
		return plainPrompt(text)
	}

	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(message.Content, &blocks) != nil {
		return ""
	}

	for _, block := range blocks {
		if text := plainPrompt(block.Text); block.Type == "text" && text != "" {
			return text
		}
	}

	return ""
}

func plainPrompt(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "<") {
		return ""
	}

	return text
}

// shorten collapses whitespace and cuts the text to threadNameLimit runes: a
// name is a label, not a preview of the conversation.
func shorten(text string) string {
	text = strings.Join(strings.Fields(text), " ")

	runes := []rune(text)
	if len(runes) <= threadNameLimit {
		return text
	}

	return strings.TrimSpace(string(runes[:threadNameLimit])) + "…"
}

// projectFolder returns the folder name Claude Code uses for a working folder.
func projectFolder(cwd string) string {
	return strings.Map(func(r rune) rune {
		if r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return r
		}

		return '-'
	}, cwd)
}

// sameFolder tolerates the hash suffix Claude Code adds to very long names.
func sameFolder(name, want string) bool {
	return name == want || len(want) > folderNameLimit && strings.HasPrefix(name, want[:folderNameLimit])
}

// before reports whether the file comes after the cursor in newest-first order.
func (f transcriptFile) before(cursor dto.Cursor) bool {
	return cmp.Or(
		cursor.SentAt.Compare(f.updated),
		bytes.Compare(cursor.ID[:], f.id[:]),
	) > 0
}

func (f transcriptFile) cursor() dto.Cursor {
	return dto.Cursor{SentAt: f.updated, ID: f.id}
}
