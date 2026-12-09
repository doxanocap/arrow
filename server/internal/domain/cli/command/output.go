package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine"
	"github.com/doxanocap/arrow/server/internal/domain/cli/clients/engine/wire"
	"github.com/doxanocap/arrow/server/internal/domain/cli/terminal"
)

func writeResult(out io.Writer, format outputFormat, cmd Command, raw []byte) error {
	operation := cmd.Name
	if operation == "take" || operation == "ack" {
		if format == outputJSON {
			// The server acknowledges the action with HTTP 204 and no document.
			_, err := fmt.Fprintln(out, "null")
			return err
		}
		label := "Take or read recorded"
		if operation == "ack" {
			label = "Receipt acknowledged"
		}
		_, err := fmt.Fprintf(out, "#%s  %s\n", terminal.OneLine(cmd.ID), label)
		return err
	}
	if format == outputJSON {
		var compact bytes.Buffer
		if err := json.Compact(&compact, raw); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, compact.String())
		return err
	}
	if operation == "send" {
		var body engine.SendResult
		if err := json.Unmarshal(raw, &body); err != nil {
			return err
		}
		for _, item := range body.Results {
			status := "Outcome unknown"
			if item.ID != "" {
				status = "Saved #" + terminal.OneLine(item.ID) + " · delivery is checked separately"
				if cmd.Send.Steer {
					status = "Steer saved #" + terminal.OneLine(item.ID) + " · delivery is checked separately"
				}
			}
			if item.Error != "" {
				if item.ID != "" {
					status += " · " + terminal.OneLine(string(item.Error))
				} else {
					status = terminal.OneLine(string(item.Error))
					if cmd.Send.ReplyTo != "" {
						switch item.Error {
						case wire.RecipientReplyNotFound:
							status = "Reply rejected: the request was not found or is not available"
						case wire.RecipientReplyConflict:
							status = "Reply rejected: the message cannot be completed in its current state"
						}
					}
				}
			}
			label := terminal.OneLine(item.To)
			if label == "" && cmd.Send.ReplyTo != "" {
				label = "#" + terminal.OneLine(cmd.Send.ReplyTo)
			}
			if _, err := fmt.Fprintf(out, "%s  %s\n", label, status); err != nil {
				return err
			}
		}
		return nil
	}
	if operation == "register" {
		var agent engine.Agent
		if err := json.Unmarshal(raw, &agent); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, terminal.OneLine(agent.ID), terminal.OneLine(agent.Role))
		return err
	}

	page, err := decodeList(operation, raw)
	if err != nil {
		return err
	}
	if len(page.Records) == 0 {
		message := "No records"
		if operation == "inbox" {
			message = "No incoming messages"
		}
		_, err := fmt.Fprintln(out, message)
		return err
	}
	for _, record := range page.Records {
		label := rowLabel(operation, record, cmd.ID)
		if _, err := fmt.Fprintln(out, label); err != nil {
			return err
		}
	}
	if page.Next != "" {
		_, err := fmt.Fprintf(out, "next_after=%s\n", terminal.OneLine(page.Next))
		return err
	}
	return nil
}
