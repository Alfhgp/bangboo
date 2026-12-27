package bangboo

import (
	"errors"
	"fmt"
	"strings"
)

var (
	errRouteSlash     = errors.New("bangboo: route must start with \"/\"")
	errRouteEmpty     = errors.New("bangboo: route has an empty segment")
	errRouteParam     = errors.New("bangboo: route param is duplicated")
	errRouteConflicts = errors.New("bangboo: route conflicts with another component")
)

type route struct {
	component *Component
	segments  []string
	static    int
}

func parseRoute(pattern string) (*route, error) {
	if !strings.HasPrefix(pattern, "/") {
		return nil, errRouteSlash
	}

	r := &route{segments: strings.Split(pattern[1:], "/")}
	seen := make(map[string]bool)

	for _, segment := range r.segments {
		name, isParam := strings.CutPrefix(segment, ":")

		switch {
		case name == "":
			return nil, errRouteEmpty
		case !isParam:
			r.static++
		case seen[name]:
			return nil, fmt.Errorf("%w: %q", errRouteParam, name)
		default:
			seen[name] = true
		}
	}

	return r, nil
}

func (r *route) shape() string {
	shape := make([]string, len(r.segments))
	for i, segment := range r.segments {
		if strings.HasPrefix(segment, ":") {
			segment = ":"
		}

		shape[i] = segment
	}

	return strings.Join(shape, "/")
}

func (r *route) match(segments []string) (map[string]string, bool) {
	if len(segments) != len(r.segments) {
		return nil, false
	}

	params := make(map[string]string)

	for i, segment := range r.segments {
		if name, ok := strings.CutPrefix(segment, ":"); ok {
			params[name] = segments[i]
		} else if segment != segments[i] {
			return nil, false
		}
	}

	return params, true
}

type router struct {
	routes []*route
	shapes map[string]string
}

func newRouter() *router {
	return &router{shapes: make(map[string]string)}
}

func (rt *router) add(c *Component) error {
	r, err := parseRoute(c.ID)
	if err != nil {
		return fmt.Errorf("component %q: %w", c.ID, err)
	}

	if existing, ok := rt.shapes[r.shape()]; ok {
		return fmt.Errorf("component %q: %w: %q", c.ID, errRouteConflicts, existing)
	}

	r.component = c
	rt.shapes[r.shape()] = c.ID
	rt.routes = append(rt.routes, r)

	return nil
}

func (rt *router) find(customID string) (*Component, map[string]string, bool) {
	if !strings.HasPrefix(customID, "/") {
		return nil, nil, false
	}

	segments := strings.Split(customID[1:], "/")

	var best *route
	var bestParams map[string]string

	for _, r := range rt.routes {
		if best != nil && r.static <= best.static {
			continue
		}

		if params, ok := r.match(segments); ok {
			best, bestParams = r, params
		}
	}

	if best == nil {
		return nil, nil, false
	}

	return best.component, bestParams, true
}
