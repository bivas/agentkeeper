// Package upstream provides shared typed errors for dashboard downstream HTTP clients.
package upstream

import "errors"

// ErrUpstreamUnavailable indicates the upstream could not satisfy the request
// (transport failure, timeout, or 5xx).
var ErrUpstreamUnavailable = errors.New("upstream unavailable")

// ErrUpstreamNotFound indicates the upstream returned 404.
var ErrUpstreamNotFound = errors.New("upstream not found")

// ErrUpstreamConflict indicates the upstream returned 409.
var ErrUpstreamConflict = errors.New("upstream conflict")

// ErrUpstreamDenied indicates the upstream returned 403.
var ErrUpstreamDenied = errors.New("upstream denied")

// ErrUpstreamRejected indicates the upstream returned an unclassified non-2xx response.
var ErrUpstreamRejected = errors.New("upstream rejected")
