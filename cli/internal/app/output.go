package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
	"github.com/doxanocap/arrow/cli/internal/clients/engine/types"
)

func writeResult(out io.Writer, format outputFormat, cmd command, raw []byte) error {
	operation := cmd.name
	if operation == "take" || operation == "ack" {
		if format == outputJSON {
			// The server acknowledges the action with HTTP 204 and no document.
			_, err := fmt.Fprintln(out, "null")
			return err
		}
		label := "Принятие или прочтение отмечено"
		if operation == "ack" {
			label = "Получение подтверждено"
		}
		_, err := fmt.Fprintf(out, "#%s  %s\n", oneLine(cmd.id), label)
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
			status := "Исход неизвестен"
			if item.ID != "" {
				status = "Сохранено #" + oneLine(item.ID) + " · доставка проверяется отдельно"
				if cmd.send.Steer {
					status = "Уточнение сохранено #" + oneLine(item.ID) + " · доставка проверяется отдельно"
				}
			}
			if item.Error != "" {
				if item.ID != "" {
					status += " · " + oneLine(string(item.Error))
				} else {
					status = oneLine(string(item.Error))
					if cmd.send.ReplyTo != "" {
						switch item.Error {
						case types.RecipientReplyNotFound:
							status = "Ответ отклонён: поручение не найдено или недоступно"
						case types.RecipientReplyConflict:
							status = "Ответ отклонён: сообщение нельзя завершить в текущем состоянии"
						}
					}
				}
			}
			label := oneLine(item.To)
			if label == "" && cmd.send.ReplyTo != "" {
				label = "#" + oneLine(cmd.send.ReplyTo)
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
		_, err := fmt.Fprintln(out, oneLine(agent.ID), oneLine(agent.Role))
		return err
	}

	page, err := decodeList(operation, raw)
	if err != nil {
		return err
	}
	if len(page.Records) == 0 {
		message := "Нет записей"
		if operation == "inbox" {
			message = "Входящих сообщений нет"
		}
		_, err := fmt.Fprintln(out, message)
		return err
	}
	for _, record := range page.Records {
		label := rowLabel(operation, record, cmd.id)
		if _, err := fmt.Fprintln(out, label); err != nil {
			return err
		}
	}
	if page.Next != "" {
		_, err := fmt.Fprintf(out, "next_after=%s\n", oneLine(page.Next))
		return err
	}
	return nil
}
