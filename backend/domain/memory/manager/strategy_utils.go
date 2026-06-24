package memory

import (
	"strconv"
	"strings"

	"github.com/cloudwego/eino/schema"
)

func estimateTokens(msgs []*schema.Message) int {
	total := 0
	for _, m := range msgs {
		if m == nil {
			continue
		}
		total += len(m.Content)
	}
	return total
}

func findPreserveStartByRounds(history []*schema.Message, rounds int) int {
	if rounds <= 0 || len(history) == 0 {
		return 0
	}

	userCount := 0
	for i := len(history) - 1; i >= 0; i-- {
		msg := history[i]
		if msg == nil {
			continue
		}
		if string(msg.Role) == "user" {
			userCount++
			if userCount >= rounds {
				return i
			}
		}
	}

	if userCount == 0 {
		if rounds >= len(history) {
			return 0
		}
		return len(history) - rounds
	}

	return 0
}

func findPreserveStartByTokens(history []*schema.Message, tokenBudget int) int {
	if tokenBudget <= 0 || len(history) == 0 {
		return 0
	}

	total := 0
	for i := len(history) - 1; i >= 0; i-- {
		msg := history[i]
		if msg == nil {
			continue
		}
		total += len(msg.Content)
		if total >= tokenBudget {
			return i
		}
	}
	return 0
}

func parseSummaryIteration(content string) int {
	if !strings.HasPrefix(content, summaryMarker) {
		return 0
	}
	idx := strings.Index(content, "iter=")
	if idx < 0 {
		return 0
	}
	rest := content[idx+len("iter="):]
	digits := ""
	for i := 0; i < len(rest); i++ {
		if rest[i] >= '0' && rest[i] <= '9' {
			digits += string(rest[i])
			continue
		}
		break
	}
	if digits == "" {
		return 0
	}
	iter, err := strconv.Atoi(digits)
	if err != nil {
		return 0
	}
	return iter
}
