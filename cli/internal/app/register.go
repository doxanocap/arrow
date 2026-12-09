package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
)

func registerInteractive(ctx context.Context, input io.Reader, prompts io.Writer, req engine.RegisterRequest, descriptionSet bool) (engine.Result, workspaceConfig, error) {
	var empty engine.Result
	session, problem := currentSession()
	if problem != nil {
		return empty, workspaceConfig{}, problem
	}
	if req.Harness == "" {
		req.Harness = session.harness
	}
	if req.SessionID == "" && session.harness == req.Harness {
		req.SessionID = session.id
	}
	if req.SessionID == "" {
		return empty, workspaceConfig{}, usageFailure("Give --session_id or register from the chosen session")
	}
	interactive := req.Key == ""
	if interactive {
		unlock, err := lockWorkspace()
		if err != nil {
			return empty, workspaceConfig{}, err
		}
		defer unlock()
	}
	cfg, err := readWorkspace()
	if err != nil {
		return empty, cfg, usageFailure("cannot read existing .arrow/config.yaml")
	}
	if !interactive && cfg.LegacyIdentity {
		unlock, err := lockWorkspace()
		if err != nil {
			return empty, cfg, err
		}
		defer unlock()
		cfg, err = readWorkspace()
		if err != nil {
			return empty, cfg, usageFailure("cannot read existing .arrow/config.yaml")
		}
	}
	reader := bufio.NewReader(input)
	prompt := func(label, fallback string) (string, error) {
		if fallback != "" {
			fmt.Fprintf(prompts, "%s [%s]: ", label, fallback)
		} else {
			fmt.Fprintf(prompts, "%s: ", label)
		}
		line, err := reader.ReadString('\n')
		if err != nil && !(err == io.EOF && len(line) > 0) {
			return "", usageFailure("registration input ended")
		}
		line = strings.TrimSpace(line)
		if line == "" {
			line = fallback
		}
		return line, nil
	}
	if interactive {
		if req.Key, err = prompt("Agent address", ""); err != nil {
			return empty, cfg, err
		}
		if req.Role, err = prompt("Role", ""); err != nil {
			return empty, cfg, err
		}
		if req.Key == "" || req.Role == "" {
			return empty, cfg, usageFailure("agent key and role are required")
		}
		if req.Description, err = prompt("Description (optional)", ""); err != nil {
			return empty, cfg, err
		}
		format, err := prompt("Format: text or json", string(cfg.Output))
		if err != nil {
			return empty, cfg, err
		}
		cfg.Output = outputFormat(format)
		if cfg.Output != outputText && cfg.Output != outputJSON {
			return empty, cfg, usageFailure("output must be text or json")
		}
	}
	client, err := engine.New(localConnection(), 10*time.Minute)
	if err != nil {
		return empty, cfg, err
	}
	defer client.Close()
	client.SetIdentity("", clientVersion)
	current := req.SessionID == session.id && req.Harness == session.harness
	existing, err := prepareRegistration(ctx, client, &req, descriptionSet || interactive, current)
	if err != nil {
		return empty, cfg, err
	}
	result, err := submitRegistration(ctx, client, req, existing)
	if err != nil {
		return empty, cfg, clientFailure(err, true, "register")
	}
	var registered engine.Agent
	if json.Unmarshal(result.Body, &registered) != nil || registered.ID != req.Key {
		return empty, cfg, &failure{
			Kind:           "protocol_error",
			Message:        "registration returned an unexpected agent_key; the server may have updated an agent, inspect it before retrying",
			OutcomeUnknown: true,
			code:           exitUnknown,
		}
	}
	if interactive || cfg.LegacyIdentity {
		if err := saveWorkspace(cfg); err != nil {
			return empty, cfg, fmt.Errorf("registration succeeded but project settings could not be saved: %w", err)
		}
	}
	return result, cfg, nil
}

// prepareRegistration reports whether the session already has an agent and
// keeps its stored description and cwd unless the caller replaces them.
func prepareRegistration(ctx context.Context, client *engine.Client, req *engine.RegisterRequest, descriptionSet, current bool) (bool, error) {
	// An explicit folder wins; otherwise the stored one, then this session's folder.
	explicit := req.CWD != nil
	if current && !explicit {
		cwd, err := os.Getwd()
		if err != nil {
			return false, usageFailure("cannot determine working directory")
		}
		req.CWD = &cwd
	}
	// Public agent records omit these fields. Read them only from this session.
	identity := sessionIdentity{harness: req.Harness, id: req.SessionID}
	key, problem := identity.header()
	if problem != nil {
		return false, problem
	}
	existing, err := client.ForSession(key).CurrentAgent(ctx)
	if err != nil {
		var apiErr *engine.Error
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 {
			return false, clientFailure(err, false, "agents")
		}
		// The server wakes a closed Claude session in its folder, so a new agent needs one.
		if req.CWD == nil {
			return false, usageFailure("Give --cwd: the working folder of this session")
		}
		return false, nil
	}
	var agent engine.Agent
	if json.Unmarshal(existing.Body, &agent) != nil || agent.ID != req.Key {
		return false, usageFailure("session already registered with another agent key")
	}
	if !descriptionSet {
		req.Description = agent.Description
	}
	if !explicit && agent.CWD != nil {
		req.CWD = agent.CWD
	}
	if req.CWD == nil {
		return false, usageFailure("Give --cwd: the working folder of this session")
	}
	return true, nil
}

// sessionDir accepts an existing absolute folder where the session works.
func sessionDir(path string) (string, *failure) {
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) {
		return "", usageFailure("The working folder must be an absolute path")
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return "", usageFailure("Working folder not found: " + path)
	}
	return filepath.Clean(path), nil
}

// submitRegistration creates a new agent or changes the one already bound to the session.
func submitRegistration(ctx context.Context, client *engine.Client, req engine.RegisterRequest, existing bool) (engine.Result, error) {
	if !existing {
		return client.Register(ctx, req)
	}
	return client.UpdateAgent(ctx, req.Key, engine.UpdateAgentRequest{
		Role:        &req.Role,
		Description: &req.Description,
		CWD:         req.CWD,
	})
}
