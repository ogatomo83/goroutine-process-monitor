package collector

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"websocket-test/model"
)

// FetchAppErrors retrieves application errors from the target's /debug/errors endpoint.
func FetchAppErrors(pprofBase string) ([]model.AppError, error) {
	url := strings.TrimRight(pprofBase, "/") + "/debug/errors"
	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("fetch app errors: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch app errors: status %d", resp.StatusCode)
	}
	var errs []model.AppError
	if err := json.NewDecoder(resp.Body).Decode(&errs); err != nil {
		return nil, fmt.Errorf("decode app errors: %w", err)
	}
	return errs, nil
}
