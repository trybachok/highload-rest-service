package handlers

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"regexp"
	"strings"
)

var bearerTokenPattern = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)

// CreateBearerAuthMiddleware проверяет общий токен до передачи запроса маршрутизатору.
func CreateBearerAuthMiddleware(token string) (func(http.Handler) http.Handler, error) {
	if !bearerTokenPattern.MatchString(token) {
		return nil, errors.New("API_BEARER_TOKEN должен содержать непустой токен в формате Bearer")
	}
	expectedToken := []byte(token)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authorization := r.Header.Values("Authorization")
			if len(authorization) == 1 {
				scheme, credentials, hasSeparator := strings.Cut(authorization[0], " ")
				if hasSeparator && strings.EqualFold(scheme, "Bearer") &&
					subtle.ConstantTimeCompare([]byte(strings.TrimLeft(credentials, " ")), expectedToken) == 1 {
					next.ServeHTTP(w, r)
					return
				}
			}

			w.Header().Set("WWW-Authenticate", "Bearer")
			writeAPIError(w, http.StatusUnauthorized, "Требуется действительный Bearer-токен.")
		})
	}, nil
}
