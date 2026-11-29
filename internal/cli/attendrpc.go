package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// rpcConn is a JSON-RPC connection over a child's standard input and output,
// one message per line: how Codex's app-server and the agents that speak ACP
// are driven. Codex's messages carry no "jsonrpc" member; ACP's carry "2.0".
type rpcConn struct {
	w       io.Writer
	jsonrpc bool

	mu      sync.Mutex
	next    int
	pending map[string]chan rpcReply
	closed  bool

	// onNotify sees each notification; onRequest answers each request the
	// agent sends. Both run on the reading goroutine, in order.
	onNotify  func(method string, params json.RawMessage)
	onRequest func(method string, params json.RawMessage) (any, *rpcError)
}

type rpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("%s (%d)", e.Message, e.Code) }

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc,omitempty"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcReply struct {
	result json.RawMessage
	err    error
}

var errRPCClosed = errors.New("the agent closed the connection")

func newRPCConn(w io.Writer, jsonrpc bool) *rpcConn {
	return &rpcConn{w: w, jsonrpc: jsonrpc, pending: map[string]chan rpcReply{}}
}

func (c *rpcConn) write(m rpcMessage) error {
	if c.jsonrpc {
		m.JSONRPC = "2.0"
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err = c.w.Write(append(data, '\n'))
	return err
}

func rawParams(params any) json.RawMessage {
	if params == nil {
		return nil
	}
	data, _ := json.Marshal(params)
	return data
}

// call sends a request and waits for its answer.
func (c *rpcConn) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, errRPCClosed
	}
	c.next++
	id := strconv.Itoa(c.next)
	reply := make(chan rpcReply, 1)
	c.pending[id] = reply
	c.mu.Unlock()
	if err := c.write(rpcMessage{ID: json.RawMessage(id), Method: method, Params: rawParams(params)}); err != nil {
		return nil, err
	}
	select {
	case r := <-reply:
		return r.result, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *rpcConn) notify(method string, params any) error {
	return c.write(rpcMessage{Method: method, Params: rawParams(params)})
}

// feed takes one line the agent wrote. Lines that are not JSON-RPC messages,
// such as a stray log line, are ignored.
func (c *rpcConn) feed(line []byte) {
	var m rpcMessage
	if json.Unmarshal(bytes.TrimSpace(line), &m) != nil {
		return
	}
	switch {
	case m.Method != "" && len(m.ID) > 0:
		var result any = map[string]any{}
		var failure *rpcError
		if c.onRequest != nil {
			result, failure = c.onRequest(m.Method, m.Params)
		} else {
			failure = &rpcError{Code: -32601, Message: "sentinel attend does not answer " + m.Method}
		}
		answer := rpcMessage{ID: m.ID}
		if failure != nil {
			answer.Error = failure
		} else {
			answer.Result = rawParams(result)
			if answer.Result == nil {
				answer.Result = json.RawMessage("null")
			}
		}
		_ = c.write(answer)
	case m.Method != "":
		if c.onNotify != nil {
			c.onNotify(m.Method, m.Params)
		}
	case len(m.ID) > 0:
		id := strings.Trim(string(m.ID), `"`)
		c.mu.Lock()
		reply := c.pending[id]
		delete(c.pending, id)
		c.mu.Unlock()
		if reply == nil {
			return
		}
		if m.Error != nil {
			reply <- rpcReply{err: m.Error}
		} else {
			reply <- rpcReply{result: m.Result}
		}
	}
}

// close fails every request still waiting: the agent is gone.
func (c *rpcConn) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	for id, reply := range c.pending {
		reply <- rpcReply{err: errRPCClosed}
		delete(c.pending, id)
	}
}

// runRPCAgent starts an agent that speaks JSON-RPC on its standard streams
// and runs converse with it. converse's context ends when the agent writes
// nothing for claudeSilence, when it exits, or when ctx ends; the agent and
// what it started are stopped afterwards in every case.
func runRPCAgent(
	ctx context.Context,
	cmd *exec.Cmd,
	jsonrpc bool,
	setup func(conn *rpcConn),
	converse func(ctx context.Context, conn *rpcConn) attendOutcome,
) (attendOutcome, string, bool) {
	stderr := &tailWriter{max: claudeTailChars}
	cmd.Stderr = stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return attendOutcome{Stop: stopNotStarted, Tail: err.Error()}, "", false
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return attendOutcome{Stop: stopNotStarted, Tail: err.Error()}, "", false
	}
	prepareProcessTree(cmd)
	if err := cmd.Start(); err != nil {
		return attendOutcome{Stop: stopNotStarted, Tail: err.Error()}, "", false
	}
	conn := newRPCConn(stdin, jsonrpc)
	setup(conn)
	talk, stop := context.WithCancel(ctx)
	defer stop()
	activity := make(chan struct{}, 1)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		defer conn.close()
		reader := bufio.NewReaderSize(stdout, 64*1024)
		for {
			line, err := reader.ReadBytes('\n')
			if len(bytes.TrimSpace(line)) > 0 {
				select {
				case activity <- struct{}{}:
				default:
				}
				conn.feed(line)
			}
			if err != nil {
				return
			}
		}
	}()
	silent := false
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		timer := time.NewTimer(claudeSilence)
		defer timer.Stop()
		for {
			select {
			case <-activity:
				if !timer.Stop() {
					<-timer.C
				}
				timer.Reset(claudeSilence)
			case <-timer.C:
				silent = true
				stop()
				return
			case <-readDone:
				stop()
				return
			case <-talk.Done():
				return
			}
		}
	}()
	out := converse(talk, conn)
	stop()
	<-watchDone
	_ = stdin.Close()
	killProcessTree(cmd)
	<-readDone
	_ = cmd.Wait()
	return out, stderr.String(), silent
}
