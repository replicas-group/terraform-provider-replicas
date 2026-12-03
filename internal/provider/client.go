package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type client struct {
	endpoint, key string
	http          *http.Client
}

func (c *client) request(ctx context.Context, method, path string, body, output any) (int, error) {
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			return 0, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint+path, &payload)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "terraform-provider-replicas")
	res, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var problem struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&problem)
		return res.StatusCode, fmt.Errorf("Replicas API returned HTTP %d for %s %s: %s", res.StatusCode, method, path, problem.Error)
	}
	if output != nil {
		if err := json.NewDecoder(res.Body).Decode(output); err != nil {
			return res.StatusCode, fmt.Errorf("invalid Replicas API response: %w", err)
		}
	}
	return res.StatusCode, nil
}

type environment struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Parent      *string `json:"source_environment_id"`
}
type environmentResponse struct {
	Environment environment `json:"environment"`
}
type sourceResponse struct {
	Source *struct {
		Kind string `json:"kind"`
	} `json:"source"`
}
type definitionResponse struct {
	Environment json.RawMessage `json:"environment"`
	Warnings    []string        `json:"warnings"`
}
type automation struct {
	ID                       string          `json:"id"`
	EnvironmentID            string          `json:"environment_id"`
	Name                     string          `json:"name"`
	Description              *string         `json:"description"`
	Enabled                  bool            `json:"enabled"`
	Prompt                   string          `json:"prompt"`
	Triggers                 json.RawMessage `json:"triggers"`
	DebounceSeconds          *int64          `json:"debounce_seconds"`
	GithubCheckNames         []string        `json:"github_check_names"`
	WorkspaceSize            *string         `json:"workspace_size"`
	WorkspaceLifecyclePolicy string          `json:"workspace_lifecycle_policy"`
	WorkspaceAutoStopMinutes *int64          `json:"workspace_auto_stop_minutes"`
	ReuseWorkspace           bool            `json:"reuse_workspace"`
	MaxRuns                  *int64          `json:"max_runs"`
	AgentProvider            *string         `json:"agent_provider"`
	Model                    *string         `json:"model"`
	ThinkingLevel            *string         `json:"thinking_level"`
	GoalMode                 *bool           `json:"goal_mode"`
	FastMode                 *bool           `json:"fast_mode"`
}
type automationResponse struct {
	Automation automation `json:"automation"`
}
type preview struct {
	Fingerprint    string            `json:"fingerprint"`
	Changes        []json.RawMessage `json:"changes"`
	MissingSecrets []string          `json:"missing_secrets"`
	Blockers       []string          `json:"blockers"`
	SourceChanged  bool              `json:"source_changed"`
}
type previewResponse struct {
	Preview preview `json:"preview"`
}

func configFile(config string) map[string]any {
	return map[string]any{"filename": "terraform.tf", "environment": json.RawMessage(config)}
}
func (c *client) preview(ctx context.Context, id, config string) (preview, error) {
	var result previewResponse
	_, err := c.request(ctx, "POST", "/v1/environments/"+id+"/config-source/preview", map[string]any{"file": configFile(config)}, &result)
	return result.Preview, err
}
