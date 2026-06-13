package http

import (
	"errors"
)

var (
	ErrRouteExists = errors.New("route already exists")
)

type Handler func(req *Request, resp *Response) error

type Route struct {
	Method string
	Path   string
}

type Router struct {
	routes map[Route]Handler
}

func NewRouter() *Router {
	return &Router{
		routes: make(map[Route]Handler),
	}
}

func (router *Router) Register(h Handler, route Route) error {
	if router.routes == nil {
		router.routes = make(map[Route]Handler)
	}
	if _, ok := router.routes[route]; ok {
		return ErrRouteExists
	}
	router.routes[route] = h
	return nil
}

func (router *Router) Lookup(route Route) (Handler, bool) {
	h, ok := router.routes[route]
	return h, ok
}
