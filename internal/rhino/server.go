package rhino

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

const serverVersion = "3.5.0"

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  interface{}     `json:"result,omitempty"`
	Error   interface{}     `json:"error,omitempty"`
}

func runServer(root string) error {
	rt := runtime{root: root, session: fmt.Sprintf("session-%s-%d", time.Now().UTC().Format("20060102T150405"), os.Getpid())}
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 65536), 32<<20)
	encoder := json.NewEncoder(os.Stdout)
	var mu sync.Mutex
	var writeErr error
	send := func(res rpcResponse) {
		mu.Lock()
		defer mu.Unlock()
		if writeErr == nil {
			writeErr = encoder.Encode(res)
		}
	}
	// Preserve request order for modeling. Health and task controls bypass the queue.
	jobs := make(chan func(), 8)
	var workers sync.WaitGroup
	workers.Add(1)
	go func() {
		defer workers.Done()
		for job := range jobs {
			job()
		}
	}()
	for scanner.Scan() {
		if len(scanner.Bytes()) == 0 {
			continue
		}
		var req rpcRequest
		if json.Unmarshal(scanner.Bytes(), &req) != nil {
			send(rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: map[string]interface{}{"code": -32700, "message": "invalid JSON"}})
			continue
		}
		if len(req.ID) == 0 {
			continue
		}
		res := rpcResponse{JSONRPC: "2.0", ID: req.ID}
		switch req.Method {
		case "initialize":
			res.Result = map[string]interface{}{"protocolVersion": "2024-11-05", "capabilities": map[string]interface{}{"tools": map[string]interface{}{}}, "serverInfo": map[string]string{"name": "rhino-mcp-server-go", "version": serverVersion}}
		case "ping":
			res.Result = map[string]interface{}{}
		case "tools/list":
			res.Result = map[string]interface{}{"tools": toolDefinitions()}
		case "tools/call":
			var p struct {
				Name      string                     `json:"name"`
				Arguments map[string]interface{}     `json:"arguments"`
				Meta      map[string]json.RawMessage `json:"_meta"`
			}
			var meta callMeta
			if json.Unmarshal(req.Params, &p) != nil {
				res.Result = resultError(errors.New("invalid tool parameters"))
			} else if raw := p.Meta["rhino-mcp/journal"]; len(raw) > 0 && json.Unmarshal(raw, &meta) != nil {
				res.Result = resultError(errors.New("invalid journal metadata"))
			} else {
				job := func() { res.Result = rt.invoke(p.Name, p.Arguments, meta); send(res) }
				if p.Name == "build_control" || p.Name == "task_status" || p.Name == "task_cancel" {
					job()
					continue
				}
				select {
				case jobs <- job:
					continue
				default:
					res.Result = resultError(errors.New("modeling queue full"))
				}
			}
		default:
			res.Error = map[string]interface{}{"code": -32601, "message": "method not found"}
		}
		send(res)
	}
	close(jobs)
	workers.Wait()
	return errors.Join(scanner.Err(), writeErr)
}

// RunServer serves MCP stdio without spawning any client process.
func RunServer() error {
	root, err := packageRoot()
	if err != nil {
		return err
	}
	return runServer(root)
}
