package httpapi

import (
	"net/http"
	"regexp"
	"strings"
)

// clientError — ошибка Mini App. Приложение убирает из неё данные дневника, сервер на это не
// полагается: пропускает только латиницу без чисел и имена файлов. Кто прислал, в журнал не пишем.
type clientError struct {
	Name    string   `json:"name"`
	Message string   `json:"message"`
	Screen  string   `json:"screen"`
	Version string   `json:"version"`
	Stack   []string `json:"stack"`
}

const (
	maxErrorText   = 200
	maxErrorFrames = 8
)

var (
	quoted     = regexp.MustCompile(`"[^"]*"?`)
	digits     = regexp.MustCompile(`\d+`)
	notLatin   = regexp.MustCompile(`[^\x20-\x7e]+`)
	frame      = regexp.MustCompile(`^[\w.-]{1,80}\.(js|tsx?):\d{1,7}:\d{1,7}$`)
	appVersion = regexp.MustCompile(`^[\w.-]{1,40}$`)
)

// scrub убирает из текста всё, что может быть данными пользователя.
func scrub(s string) string {
	s = quoted.ReplaceAllString(s, `"…"`)
	s = notLatin.ReplaceAllString(s, "…")
	s = digits.ReplaceAllString(s, "N")

	if r := []rune(s); len(r) > maxErrorText {
		s = string(r[:maxErrorText])
	}

	return s
}

func (s *Server) postClientError(w http.ResponseWriter, r *http.Request) {
	var in clientError
	if !decode(w, r, &in) {
		return
	}

	frames := make([]string, 0, maxErrorFrames)

	for _, f := range in.Stack {
		if len(frames) < maxErrorFrames && frame.MatchString(f) {
			frames = append(frames, f)
		}
	}

	version := in.Version
	if !appVersion.MatchString(version) {
		version = "unknown"
	}

	name, screen := scrub(in.Name), scrub(in.Screen)
	s.Log.WarnContext(r.Context(), "client error", "name", name, "message", scrub(in.Message), "screen", screen,
		"version", version, "stack", strings.Join(frames, " "))

	if s.Alert != nil {
		s.Alert("ошибка в приложении, " + name + " на экране " + screen + ", версия " + version)
	}

	w.WriteHeader(http.StatusNoContent)
}
