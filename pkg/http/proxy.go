package http

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Proxy struct {
	BackendAddr  []string
	serverIndex  atomic.Int64
	serverHealth []bool
	mutex        sync.RWMutex
	connectionPool map[string]chan net.Conn
}

func NewProxy(addr ...string) *Proxy {
	health := make([]bool, len(addr))
	for i := range health {
		health[i] = true
	}
	connPool := make(map[string]chan net.Conn)
	for _,v := range addr{
		connPool[v] = make(chan net.Conn, 3)
	}
	return &Proxy{BackendAddr: addr, serverHealth: health,connectionPool: connPool}
}

func (p *Proxy) HealthCheck() {
	var wg sync.WaitGroup
	for idx, server := range p.BackendAddr {
		wg.Add(1)
		go func(idx int, server string) {
			defer wg.Done()
			conn, err := net.DialTimeout("tcp", server, 2*time.Second)
			if err != nil {
				p.mutex.Lock()
				p.serverHealth[idx] = false
				p.mutex.Unlock()
				connPool := p.connectionPool[p.BackendAddr[idx]]
				emptyPool := false
				for !emptyPool{
					select{
					case conn = <- connPool:
						conn.Close()
					default:
						emptyPool = true
					}
				}
			}else{
				conn.Close()
				p.mutex.Lock()
				p.serverHealth[idx] = true
				p. mutex.Unlock()
			}
		}(idx, server)
	}
	wg.Wait()
}

func (p *Proxy) Handle(req *Request, resp *Response) error {
	serverIdx := int64(0)
	serversChecked := make(map[int64]struct{})
	for {
		idx := p.serverIndex.Add(1) - 1
		serverIdx = idx % int64(len(p.BackendAddr))
		p.mutex.RLock()
		healthy := p.serverHealth[serverIdx] 
		p.mutex.RUnlock()
		if healthy{
			break
		}
		serversChecked[serverIdx] = struct{}{}
		if len(serversChecked) >= len(p.BackendAddr) {
			return fmt.Errorf("no active server available")
		}
	}
	var conn net.Conn
	var err error
	connPool := p.connectionPool[p.BackendAddr[serverIdx]]
	select {
	case conn = <-connPool:
	default:
		conn, err = net.DialTimeout("tcp", p.BackendAddr[serverIdx], time.Second*3)
	}
	if err != nil {
		return err
	}
	err = SerializeRequest(req, conn)
	if err != nil {
		conn.Close()
		return err
	}
	proxyResp, err := ParseResponse(bufio.NewReader(conn))
	if err != nil {
		conn.Close()
		return err
	}
	resp.StatusCode = proxyResp.StatusCode
	resp.StatusText = proxyResp.StatusText
	resp.Headers = proxyResp.Headers
	resp.Body = proxyResp.Body

	if proxyResp.Protocol == "HTTP/1.0" {
		conn.Close()
		return nil
	}
	if connHeader,ok := resp.Headers["connection"];ok{
		if strings.ToLower(connHeader[0]) == "close"{
			conn.Close()
			return nil
		}
	}
	select {
	case connPool <- conn:
	default:
		conn.Close()
	}
	return nil
}

