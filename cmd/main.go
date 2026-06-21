package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
	myhttp "github.com/vivek-68/load-balancer/pkg/http"
)

func handleHealth(req *myhttp.Request, resp *myhttp.Response) error {
	resp.Protocol = "HTTP/1.1"
	resp.StatusCode = 200
	resp.StatusText = "OK"
	return nil
}

func handleEcho(req *myhttp.Request, resp *myhttp.Response) error {
	resp.Protocol = "HTTP/1.1"
	resp.StatusCode = 200
	resp.StatusText = "OK"
	resp.Body = req.Body
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listener, err := net.Listen("tcp", ":8000")
	if err != nil {
		log.Fatal("some error while creating listener:", err)
	}
	go func() {
		<-ctx.Done()
		listener.Close()
	}()
	var wg sync.WaitGroup
	errCh := make(chan error)
	go func() {
		for err := range errCh {
			fmt.Println("error: ", err)
		}
	}()
	router := myhttp.NewRouter()
	router.Register(handleHealth, myhttp.Route{Method: "GET", Path: "/health"})
	router.Register(handleEcho, myhttp.Route{Method: "POST", Path: "/echo"})
	proxyServer := myhttp.NewProxy("127.0.0.1:6000", "127.0.0.1:6001")
	ticker := time.NewTicker(3 * time.Second)
	go func() {
		for {
			select {
			case <-ticker.C:
				proxyServer.HealthCheck()
			case <-ctx.Done():
				ticker.Stop()
				return
			}
		}
	}()
	rateLimiter := myhttp.NewRateLimiter(0.5,5)
	for {
		conn, err := listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				break
			}
			log.Println("some error while accepting connection:", err)
			continue
		}
		wg.Add(1)
		go func(conn net.Conn) {
			defer wg.Done()
			conn.SetReadDeadline(time.Now().Add(time.Second * 5))
			err := handleConnection(conn, router, proxyServer,rateLimiter)
			if err != nil {
				errCh <- err
			}
		}(conn)
	}
	wg.Wait()
	close(errCh)
}

func handleConnection(conn net.Conn, router *myhttp.Router, proxy *myhttp.Proxy,rateLimiter *myhttp.RateLimiter) error {
	defer conn.Close()
	host,_,err := net.SplitHostPort(conn.RemoteAddr().String())
	if err != nil{
		return err
	}
	if !rateLimiter.Check(host){
		resp := myhttp.NewResponse()
		resp.StatusCode = 429
		resp.StatusText = "Too many requests"
		myhttp.WriteResponse(conn,resp)
		return nil
	}
	log.Printf("New connection from %s\n", conn.RemoteAddr().String())
	reader := bufio.NewReader(conn)
	req, err := myhttp.ParseRequest(reader)
	conn.SetWriteDeadline(time.Now().Add(time.Second * 2))
	resp := myhttp.NewResponse()
	if err != nil {
		resp.StatusCode = 400
		resp.StatusText = "Bad Request"
		myhttp.WriteResponse(conn, resp)
		return err
	}
	route := myhttp.Route{Method: req.Method, Path: req.Path}
	h, ok := router.Lookup(route)
	if !ok {
		req.Headers["x-forwarded-for"] = append(req.Headers["x-forwarded-for"],host)
		err = proxy.Handle(req, resp)
		if err != nil {
			resp.StatusCode = 502
			resp.StatusText = "Bad Gateway"
			myhttp.WriteResponse(conn, resp)
			return err
		}
	} else {
		err = h(req, resp)
	}
	if err != nil {
		return err
	}
	err = myhttp.WriteResponse(conn, resp)
	if err != nil {
		err = fmt.Errorf("error while writing response to tcp stream %w", err)
		return err
	}
	return nil
}
