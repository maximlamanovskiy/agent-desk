package desktop

import (
	"context"
	"slices"
	"strings"
	"time"
)

func (Host) ThreadNames(ctx context.Context, ids []string) (map[string]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	c, err := connect(ctx)
	if err != nil {
		return nil, err
	}
	defer c.close()
	names := map[string]string{}
	for batch := range slices.Chunk(ids, 100) {
		if err := c.listNames(batch, names, false); err != nil {
			return nil, err
		}
		missing := slices.DeleteFunc(slices.Clone(batch), func(id string) bool { _, ok := names[id]; return ok })
		if len(missing) == 0 {
			continue
		}
		if err := c.listNames(missing, names, true); err != nil {
			return nil, err
		}
	}
	return names, nil
}

func (c *client) listNames(ids []string, names map[string]string, archived bool) error {
	body := params{"archived": archived, "includedThreadIds": ids, "limit": 100, "modelProviders": []string{}, "sourceKinds": []string{"cli", "vscode", "exec", "appServer", "subAgent", "subAgentReview", "subAgentCompact", "subAgentThreadSpawn", "subAgentOther", "unknown"}}
	var result struct {
		Data []struct{ ID, Name, AgentNickname string }
	}
	if err := c.call(2, "thread/list", body, &result); err != nil {
		return err
	}
	for _, thread := range result.Data {
		name := strings.TrimSpace(thread.Name)
		if name == "" {
			name = strings.TrimSpace(thread.AgentNickname)
		}
		names[thread.ID] = name
	}
	return nil
}
