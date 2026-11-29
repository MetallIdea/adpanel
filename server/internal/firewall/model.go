package firewall

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Action представляет допустимое действие правила UFW.
type Action string

const (
	ActionAllow Action = "allow"
	ActionDeny  Action = "deny"
	ActionReject Action = "reject"
	ActionLimit  Action = "limit"
)

// Valid проверяет, что action является допустимым значением.
func (a Action) Valid() bool {
	switch a {
	case ActionAllow, ActionDeny, ActionReject, ActionLimit:
		return true
	}
	return false
}

// Direction представляет направление правила UFW.
type Direction string

const (
	DirectionIn  Direction = "in"
	DirectionOut Direction = "out"
)

// Valid проверяет, что direction является допустимым значением.
func (d Direction) Valid() bool {
	switch d {
	case DirectionIn, DirectionOut:
		return true
	}
	return false
}

// Rule — модель правила Firewall, полученная из UFW или возвращаемая API.
type Rule struct {
	ID          int    `json:"id"`
	Port        string `json:"port"`
	Protocol    string `json:"protocol"`
	Action      string `json:"action"`
	Direction   string `json:"direction"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Comment     string `json:"comment"`
}

// RuleCreateRequest — входные данные для создания правила.
type RuleCreateRequest struct {
	Port      string `json:"port"`
	Protocol  string `json:"protocol"`
	Action    string `json:"action"`
	Direction string `json:"direction"`
	Source    string `json:"source"`
	Comment   string `json:"comment"`
}

// Validate проверяет входные данные на создание правила.
// Возвращает ошибку с понятным сообщением при невалидных данных.
func (r *RuleCreateRequest) Validate() error {
	if err := ValidatePort(r.Port); err != nil {
		return fmt.Errorf("port: %w", err)
	}

	if err := ValidateProtocol(r.Protocol); err != nil {
		return fmt.Errorf("protocol: %w", err)
	}

	if err := ValidateAction(Action(r.Action)); err != nil {
		return fmt.Errorf("action: %w", err)
	}

	if err := ValidateDirection(Direction(r.Direction)); err != nil {
		return fmt.Errorf("direction: %w", err)
	}

	if err := ValidateSource(r.Source); err != nil {
		return fmt.Errorf("source: %w", err)
	}

	if err := ValidateComment(r.Comment); err != nil {
		return fmt.Errorf("comment: %w", err)
	}

	return nil
}

// ValidatePort проверяет порт или диапазон портов.
// Допустимые форматы:
//   - одиночный порт: "80", "22", "8080"
//   - диапазон портов: "8000:8100"
//   - список портов: "80,443,8080"
func ValidatePort(port string) error {
	if port == "" {
		return fmt.Errorf("port is required")
	}

	// Проверяем на наличие запятых (список портов)
	if strings.Contains(port, ",") {
		parts := strings.Split(port, ",")
		for _, part := range parts {
			trimmed := strings.TrimSpace(part)
			if trimmed == "" {
				return fmt.Errorf("empty port in list %q", port)
			}
			if err := validatePortPart(trimmed); err != nil {
				return fmt.Errorf("invalid port in list %q: %w", trimmed, err)
			}
		}
		return nil
	}

	return validatePortPart(port)
}

// validatePortPart проверяет одиночный порт или диапазон.
func validatePortPart(part string) error {
	// Проверяем диапазон (например, "8000:8100")
	if strings.Contains(part, ":") {
		parts := strings.Split(part, ":")
		if len(parts) != 2 {
			return fmt.Errorf("invalid port range format %q", part)
		}
		start, err := strconv.Atoi(parts[0])
		if err != nil {
			return fmt.Errorf("invalid range start %q", parts[0])
		}
		end, err := strconv.Atoi(parts[1])
		if err != nil {
			return fmt.Errorf("invalid range end %q", parts[1])
		}
		if start < 1 || start > 65535 {
			return fmt.Errorf("range start must be between 1 and 65535, got %d", start)
		}
		if end < 1 || end > 65535 {
			return fmt.Errorf("range end must be between 1 and 65535, got %d", end)
		}
		if start > end {
			return fmt.Errorf("range start %d must be <= end %d", start, end)
		}
		return nil
	}

	// Одиночный порт
	port, err := strconv.Atoi(part)
	if err != nil {
		return fmt.Errorf("invalid port %q", part)
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535, got %d", port)
	}
	return nil
}

// ValidateProtocol проверяет протокол.
// Допустимые значения: "tcp", "udp".
func ValidateProtocol(protocol string) error {
	if protocol == "" {
		return fmt.Errorf("protocol is required")
	}
	p := strings.ToLower(protocol)
	if p != "tcp" && p != "udp" {
		return fmt.Errorf("protocol must be 'tcp' or 'udp', got %q", protocol)
	}
	return nil
}

// ValidateAction проверяет действие.
// Допустимые значения: "allow", "deny", "reject", "limit".
func ValidateAction(action Action) error {
	if !action.Valid() {
		return fmt.Errorf("action must be one of 'allow', 'deny', 'reject', 'limit', got %q", action)
	}
	return nil
}

// ValidateDirection проверяет направление.
// Допустимые значения: "in", "out".
func ValidateDirection(direction Direction) error {
	if !direction.Valid() {
		return fmt.Errorf("direction must be 'in' or 'out', got %q", direction)
	}
	return nil
}

// ValidateSource проверяет источник.
// Допустимые значения: "any" (case-insensitive), валидный IP или CIDR.
func ValidateSource(source string) error {
	if source == "" {
		return fmt.Errorf("source is required")
	}
	if strings.ToLower(source) == "any" {
		return nil
	}

	// Проверяем IP или CIDR
	if _, err := netip.ParseAddr(source); err == nil {
		return nil
	}

	// Проверяем CIDR
	if _, err := netip.ParsePrefix(source); err == nil {
		return nil
	}

	return fmt.Errorf("source must be 'any', a valid IP address, or CIDR, got %q", source)
}

// ValidateComment проверяет комментарий.
// Максимальная длина — 255 символов.
func ValidateComment(comment string) error {
	if utf8.RuneCountInString(comment) > 255 {
		return fmt.Errorf("comment must not exceed 255 characters, got %d", utf8.RuneCountInString(comment))
	}
	return nil
}
