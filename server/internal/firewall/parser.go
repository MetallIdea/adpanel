package firewall

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Status представляет статус UFW.
type Status string

const (
	StatusActive   Status = "active"
	StatusInactive Status = "inactive"
)

// ParseResult содержит результат парсинга вывода UFW.
type ParseResult struct {
	Status Status
	Rules  []Rule
}

// regex для строк с направлением (IN/OUT между Action и Source).
// Группы: 1=ID, 2=Port, 3=Action, 4=Direction, 5=From
// Пример: [ 1] 22/tcp ALLOW IN Anywhere
var ruleRegexWithDir = regexp.MustCompile(
	`^\[\s*(\d+)\]\s+(\S+(?:\s+\S+)?)\s+(ALLOW|DENY|REJECT|LIMIT)\s+(IN|OUT)\s+(\S+(?:\s+\S+)*)$`,
)

// regex для строк без направления (Source идёт сразу после Action).
// Группы: 1=ID, 2=Port, 3=Action, 4=From
// Пример: [ 1] 22/tcp ALLOW Anywhere
var ruleRegexNoDir = regexp.MustCompile(
	`^\[\s*(\d+)\]\s+(\S+(?:\s+\S+)?)\s+(ALLOW|DENY|REJECT|LIMIT)\s+(\S+(?:\s+\S+)*)$`,
)

// headerRegex ищет заголовок таблицы по наличию колонок To, Action, From.
var headerRegex = regexp.MustCompile(`(?i)\bTo\b.*\bAction\b.*\bFrom\b`)

// statusRegex извлекает статус из первой строки.
var statusRegex = regexp.MustCompile(`^Status:\s*(\S+)`)

// ParseStatusNumbered парсит вывод команды `ufw status numbered`.
//
// Возвращает:
//   - ParseResult со статусом и списком правил;
//   - ошибку при некорректном или неподдерживаемом формате.
func ParseStatusNumbered(output string) (*ParseResult, error) {
	if output == "" {
		return nil, fmt.Errorf("ufw status output is empty")
	}

	lines := strings.Split(output, "\n")
	if len(lines) == 0 {
		return nil, fmt.Errorf("ufw status output is empty")
	}

	// 1. Извлекаем статус.
	status, err := parseStatusLine(lines[0])
	if err != nil {
		return nil, fmt.Errorf("parse status: %w", err)
	}

	result := &ParseResult{
		Status: status,
		Rules:  []Rule{},
	}

	// Если inactive — правил нет.
	if status == StatusInactive {
		return result, nil
	}

	// 2. Ищем заголовок таблицы.
	headerIdx := findHeaderLine(lines)
	if headerIdx < 0 {
		return nil, fmt.Errorf("ufw status output: unknown format, no table header found")
	}

	// 3. Парсим правила.
	for i := headerIdx + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}

		rule, err := parseRuleLine(line)
		if err != nil {
			return nil, fmt.Errorf("parse rule line %d: %w", i+1, err)
		}
		if rule != nil {
			result.Rules = append(result.Rules, *rule)
		}
	}

	return result, nil
}

// parseStatusLine извлекает статус из строки "Status: active" или "Status: inactive".
func parseStatusLine(line string) (Status, error) {
	line = strings.TrimSpace(line)
	matches := statusRegex.FindStringSubmatch(line)
	if matches == nil {
		return "", fmt.Errorf("expected 'Status: active|inactive', got %q", line)
	}
	s := Status(strings.ToLower(matches[1]))
	if s != StatusActive && s != StatusInactive {
		return "", fmt.Errorf("unknown status %q", s)
	}
	return s, nil
}

// findHeaderLine ищет строку заголовка таблицы.
func findHeaderLine(lines []string) int {
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if headerRegex.MatchString(trimmed) {
			return i
		}
	}
	return -1
}

// extractComment извлекает комментарий из строки (всё после первого #).
// Возвращает строку без комментария и сам комментарий.
func extractComment(line string) (string, string) {
	if idx := strings.Index(line, "#"); idx >= 0 {
		comment := strings.TrimSpace(line[idx+1:])
		return strings.TrimSpace(line[:idx]), comment
	}
	return line, ""
}

// isValidSource проверяет, что source — допустимое значение UFW.
// Допустимые значения: "any"/"anywhere" (case-insensitive, с опциональным (v6)), IP, CIDR.
func isValidSource(source string) bool {
	if source == "" {
		return false
	}
	lower := strings.ToLower(source)
	if lower == "any" || lower == "anywhere" || lower == "any (v6)" || lower == "anywhere (v6)" {
		return true
	}
	// Проверяем IP или CIDR.
	if _, err := parseIPOrCIDR(source); err == nil {
		return true
	}
	return false
}

// parseIPOrCIDR пытается распарсить IP или CIDR.
func parseIPOrCIDR(s string) (string, error) {
	// Пробуем как IP.
	if _, err := parseIP(s); err == nil {
		return s, nil
	}
	// Пробуем как CIDR.
	if _, _, err := parseCIDR(s); err == nil {
		return s, nil
	}
	return "", fmt.Errorf("invalid IP or CIDR: %q", s)
}

// parseIP пытается распарсить IP-адрес.
func parseIP(s string) (string, error) {
	// Простая проверка: содержит ли только цифры, точки и двоеточия
	if strings.Contains(s, ".") {
		parts := strings.Split(s, ".")
		if len(parts) != 4 {
			return "", fmt.Errorf("invalid IPv4")
		}
		for _, p := range parts {
			if len(p) == 0 || len(p) > 3 {
				return "", fmt.Errorf("invalid IPv4 part")
			}
		}
		return s, nil
	}
	if strings.Contains(s, ":") {
		// IPv6 — упрощённая проверка
		return s, nil
	}
	return "", fmt.Errorf("not an IP")
}

// parseCIDR пытается распарсить CIDR-нотацию.
func parseCIDR(s string) (string, string, error) {
	parts := strings.SplitN(s, "/", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid CIDR")
	}
	if parts[1] == "" {
		return "", "", fmt.Errorf("invalid CIDR prefix length")
	}
	return parts[0], parts[1], nil
}

// parseRuleLine разбирает одну строку правила.
// Если строка не является правилом (пустая, заголовок), возвращает nil, nil.
func parseRuleLine(line string) (*Rule, error) {
	// Извлекаем комментарий до парсинга regex.
	cleanLine, comment := extractComment(line)

	// Строка без [N] — не правило.
	if !strings.HasPrefix(strings.TrimSpace(cleanLine), "[") {
		return nil, nil
	}

	var m []string
	var matchedWithDir bool

	// Сначала пробуем с направлением (IN/OUT), потом без.
	m = ruleRegexWithDir.FindStringSubmatch(cleanLine)
	if m != nil {
		matchedWithDir = true
	} else {
		m = ruleRegexNoDir.FindStringSubmatch(cleanLine)
	}

	if m == nil {
		return nil, fmt.Errorf("unparseable rule line: %q", line)
	}

	// Парсим ID с обработкой ошибки.
	id, err := strconv.Atoi(m[1])
	if err != nil {
		return nil, fmt.Errorf("invalid rule ID %q: %w", m[1], err)
	}
	if id < 1 {
		return nil, fmt.Errorf("rule ID must be positive, got %d", id)
	}

	port := m[2]
	action := strings.ToLower(m[3])

	var direction, source string

	if matchedWithDir || len(m) >= 6 {
		// ruleRegexWithDir: groups 1=ID, 2=Port, 3=Action, 4=Dir, 5=From
		direction = strings.ToLower(m[4])
		source = m[5]
	} else {
		// ruleRegexNoDir: groups 1=ID, 2=Port, 3=Action, 4=From
		source = m[4]
	}

	// Валидация direction.
	if direction != "" && direction != "in" && direction != "out" {
		return nil, fmt.Errorf("invalid direction %q in rule %d", direction, id)
	}

	// Валидация source.
	if !isValidSource(source) {
		return nil, fmt.Errorf("invalid source %q in rule %d", source, id)
	}

	// Извлекаем протокол из port.
	protocol := extractProtocol(port)

	return &Rule{
		ID:          id,
		Port:        port,
		Protocol:    protocol,
		Action:      action,
		Direction:   direction,
		Source:      source,
		Destination: "",
		Comment:     comment,
	}, nil
}

// extractProtocol извлекает протокол из поля port.
// Примеры: "22/tcp" → "tcp", "8000:8100/tcp" → "tcp", "any" → "any".
func extractProtocol(port string) string {
	port = strings.ToLower(port)
	// Убираем (v6) если есть.
	port = strings.TrimSuffix(port, " (v6)")

	if strings.Contains(port, "/") {
		parts := strings.Split(port, "/")
		return parts[len(parts)-1]
	}
	if port == "any" {
		return "any"
	}
	return ""
}
