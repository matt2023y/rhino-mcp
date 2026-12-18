package rhino

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Shared by the MCP process and standalone tool, independent of the journal
// lock held during replay. The control file never contains commands or scripts.
type buildControl struct {
	Stopped  bool     `json:"stopped"`
	Paused   bool     `json:"paused"`
	Single   bool     `json:"single"`
	Seconds  *float64 `json:"seconds,omitempty"`
	Progress string   `json:"progress,omitempty"`
	State    string   `json:"state,omitempty"`
}

func structured(v map[string]any) toolResult {
	raw, _ := json.Marshal(v)
	return toolResult{Structured: v, Content: []toolContent{{Type: "text", Text: string(raw)}}}
}

func atomicFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".rhino-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func control(path string, change func(*buildControl) bool) (buildControl, error) {
	var c buildControl
	path += ".control.json"
	var unlock func()
	var err error
	for i := 0; i < 50; i++ {
		unlock, err = acquireLock(path)
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		return c, err
	}
	defer unlock()
	raw, err := os.ReadFile(path)
	if err == nil {
		if err = json.Unmarshal(raw, &c); err != nil {
			return c, err
		}
	} else if !os.IsNotExist(err) {
		return c, err
	}
	if c.Seconds != nil && (*c.Seconds < 0 || *c.Seconds > 3600) {
		return c, errors.New("invalid interval")
	}
	if change != nil && change(&c) {
		raw, err = json.Marshal(c)
		if err == nil {
			err = atomicFile(path, raw)
		}
		return c, err
	}
	return c, nil
}

func buildCommand(root string, args map[string]any) toolResult {
	model, _ := args["model"].(string)
	action, _ := args["action"].(string)
	path, err := journalPath(root, model)
	if err != nil {
		return resultError(err)
	}
	seconds, ok := args["seconds"].(float64)
	switch action {
	case "speed":
		if !ok || seconds < 0 || seconds > 3600 {
			return resultError(errors.New("speed requires seconds between 0 and 3600"))
		}
	case "pause", "resume", "stop", "step", "status", "reset":
	default:
		return resultError(errors.New("unknown build action"))
	}
	c, err := control(path, func(c *buildControl) bool {
		switch action {
		case "speed":
			c.Seconds = &seconds
		case "reset":
			c.Seconds = nil
		case "pause", "resume", "step", "stop":
			c.Stopped = action == "stop"
			c.Paused = action != "resume"
			c.Single = action == "step"
		default:
			return false
		}
		return true
	})
	if err != nil {
		return resultError(err)
	}
	return structured(map[string]any{"model": model, "control": c})
}

// A paused live call returns immediately, without an orphan request in the
// journal. Replay waits and retains its position until a step or resume.
func (b *binding) permit(path, progress string, delay time.Duration, replay, explicit bool) (time.Duration, error) {
	for {
		allowed := false
		interval := delay
		c, err := control(path, func(c *buildControl) bool {
			if c.Seconds != nil && !explicit {
				interval = time.Duration(*c.Seconds * float64(time.Second))
			}
			if c.Paused && !c.Single {
				return false
			}
			if time.Since(b.lastStep) < interval {
				return false
			}
			c.Single = false
			c.Progress = progress
			c.State = "running"
			allowed = true
			return true
		})
		if err != nil {
			return 0, err
		}
		if allowed {
			return interval, nil
		}
		if c.Stopped {
			return 0, errors.New("build stopped at step boundary; inspect before resuming")
		}
		if c.Paused && !c.Single {
			if !replay {
				return 0, errors.New("build paused; use build_control step or resume and resubmit")
			}
			time.Sleep(100 * time.Millisecond)
		} else {
			time.Sleep(min(100*time.Millisecond, interval-time.Since(b.lastStep)))
		}
	}
}
func finishProgress(path string, err error) {
	_, _ = control(path, func(c *buildControl) bool {
		c.State = "completed"
		if err != nil {
			c.State = "failed"
		}
		return true
	})
}
func stepLabel(e journalEvent, index, total int) string {
	count := fmt.Sprint(index)
	if total > 0 {
		count = fmt.Sprintf("%d/%d %d%%", index, total, 100*index/total)
	}
	label := []rune(e.Label)
	if len(label) > 96 {
		label = label[:96]
	}
	return fmt.Sprintf("[%s] %s %s %s %s", count, e.Model, e.Stage, e.Part, string(label))
}
